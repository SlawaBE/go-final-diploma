package processor

import (
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type stubAudioSource struct {
	key string
	err error
}

func (s *stubAudioSource) GetAudioKeyByID(_ context.Context, _ uint64) (string, error) {
	return s.key, s.err
}

type stubAudioLoader struct {
	rc  io.ReadCloser
	err error
}

func (s *stubAudioLoader) Load(string) (io.ReadCloser, error) {
	return s.rc, s.err
}

type nopCloser struct{ io.Reader }

func (nopCloser) Close() error { return nil }

func newTestWhisper(t *testing.T, server string, audio io.Reader) *WhisperTranscriber {
	t.Helper()
	tr := NewWhisperTranscriber(&stubAudioSource{key: "audio-key"}, &stubAudioLoader{rc: nopCloser{audio}}, server)
	tr.backoff = time.Millisecond
	return tr
}

const jsonTextResponse = `{"result":{"language":"ru","text":"привет мир"}}`

func TestWhisperTranscriber_Success(t *testing.T) {
	var (
		gotFields = map[string]string{}
		gotFile   string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != whisperInferencePath {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || !strings.HasPrefix(mediaType, "multipart/") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mr := multipart.NewReader(r.Body, params["boundary"])
		for {
			part, err := mr.NextPart()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Errorf("разбор multipart: %v", err)
				return
			}
			data, err := io.ReadAll(part)
			if err != nil {
				t.Errorf("чтение части: %v", err)
				return
			}
			if part.FormName() == "file" {
				gotFile = string(data)
			} else {
				gotFields[part.FormName()] = string(data)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(jsonTextResponse))
	}))
	defer srv.Close()

	tr := newTestWhisper(t, srv.URL, strings.NewReader("аудио-данные"))

	text, err := tr.Transcribe(context.Background(), 42)
	if err != nil {
		t.Fatalf("Transcribe: unexpected error: %v", err)
	}
	if text != "привет мир" {
		t.Errorf("ожидался %q, получен %q", "привет мир", text)
	}
	if gotFile != "аудио-данные" {
		t.Errorf("файл получен не полностью: %q", gotFile)
	}
	if gotFields["temperature"] != "0" || gotFields["response_format"] != "json" {
		t.Errorf("неожиданные поля формы: %v", gotFields)
	}
}

func TestWhisperTranscriber_TranscriptionSegments(t *testing.T) {
	// whisper.cpp отдаёт сегменты позиционным массивом [timestamps, offsets, text],
	// остальные серверы — объектом {"text": ...}; поддерживаются оба варианта.
	for _, tc := range []struct {
		name string
		body string
	}{
		{
			name: "positional",
			body: `{"result":{"transcription":[[[0.0,2.5],[0,250],"раз "],[[2.5,5.0],[250,500],"два"]]}}`,
		},
		{
			name: "object",
			body: `{"result":{"transcription":[{"text":"раз "},{"text":"два"}]}}`,
		},
		{
			// Реальный формат whisper.cpp: массив сегментов, каждый —
			// объект с text/timestamps/offsets.
			name: "whisper.cpp array of segment objects",
			body: `{"result":{"transcription":[[{"offsets":{"from":0,"to":250},"text":"раз ","timestamps":{"from":0,"to":2.5}},{"offsets":{"from":250,"to":500},"text":"два","timestamps":{"from":2.5,"to":5.0}}]]}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			text, err := newTestWhisper(t, srv.URL, strings.NewReader("a")).Transcribe(context.Background(), 1)
			if err != nil {
				t.Fatalf("Transcribe: unexpected error: %v", err)
			}
			if text != "раз  два" {
				t.Errorf("ожидался %q, получен %q", "раз  два", text)
			}
		})
	}
}

func TestWhisperTranscriber_RetriesOnFailure(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(jsonTextResponse))
	}))
	defer srv.Close()

	text, err := newTestWhisper(t, srv.URL, strings.NewReader("a")).Transcribe(context.Background(), 1)
	if err != nil {
		t.Fatalf("Transcribe: unexpected error: %v", err)
	}
	if text != "привет мир" {
		t.Errorf("неожиданный текст: %q", text)
	}
	if calls != 3 {
		t.Errorf("ожидалось 3 запроса, получено %d", calls)
	}
}

func TestWhisperTranscriber_GivesUpAfterAttempts(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	tr := newTestWhisper(t, srv.URL, strings.NewReader("a"))
	if _, err := tr.Transcribe(context.Background(), 1); err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if calls != tr.attempts {
		t.Errorf("ожидалось %d запросов, получено %d", tr.attempts, calls)
	}
}

func TestWhisperTranscriber_MissingAudio(t *testing.T) {
	tr := NewWhisperTranscriber(&stubAudioSource{key: "k"}, &stubAudioLoader{err: errors.New("no file")}, "http://unused")
	if _, err := tr.Transcribe(context.Background(), 1); err == nil {
		t.Fatal("ожидалась ошибка")
	}
}

// TestWhisperTranscriber_StalledServerDoesNotHang: сервер отвечает 500,
// не читая тело. Отмена контекста должна прервать запрос, даже если
// записывающая горутина заблокировалась на pipe.
func TestWhisperTranscriber_StalledServerDoesNotHang(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	stall := make(chan struct{})
	audio := &blockingReader{gate: stall, blocked: make(chan struct{})}
	tr := NewWhisperTranscriber(
		&stubAudioSource{key: "k"},
		&stubAudioLoader{rc: nopCloser{audio}},
		srv.URL,
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-audio.blocked
		cancel()
	}()

	done := make(chan error, 1)
	go func() {
		_, err := tr.Transcribe(ctx, 1)
		done <- err
	}()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("ожидалась ошибка отмены контекста, получено: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Transcribe завис после отмены контекста")
	}
	close(stall)
}

// blockingReader блокируется на первом чтении до открытия gate,
// после чего отдаёт EOF.
type blockingReader struct {
	gate    chan struct{}
	blocked chan struct{}
	once    sync.Once
}

func (b *blockingReader) Read(p []byte) (int, error) {
	b.once.Do(func() {
		close(b.blocked)
		<-b.gate
	})
	return 0, io.EOF
}

// gateReader пропускает чтение только после openGate: если бы клиент
// буферизовал файл целиком до отправки, Transcribe заблокировался бы здесь.
type gateReader struct {
	inner    io.Reader
	gate     <-chan struct{}
	blocked  chan struct{}
	readDone chan struct{}
}

func (g *gateReader) Read(p []byte) (int, error) {
	select {
	case <-g.gate:
	default:
		close(g.blocked)
		<-g.gate
	}
	n, err := g.inner.Read(p)
	if err != nil {
		close(g.readDone)
	}
	return n, err
}

// TestWhisperTranscriber_Streams verifies that audio is pulled from the
// reader only while the request is being sent: the server reads bytes
// before the client finishes producing the file, i.e. the whole file is
// never held in memory.
func TestWhisperTranscriber_Streams(t *testing.T) {
	const chunkSize = 64 << 10
	const chunks = 4

	srvDone := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(srvDone)
		_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil {
			t.Errorf("parse content type: %v", err)
			return
		}
		mr := multipart.NewReader(r.Body, params["boundary"])
		for {
			part, err := mr.NextPart()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Errorf("read multipart: %v", err)
				return
			}
			if part.FormName() != "file" {
				continue
			}
			if _, err = io.Copy(io.Discard, part); err != nil {
				t.Errorf("read file part: %v", err)
				return
			}
		}
		_, _ = w.Write([]byte(jsonTextResponse))
	}))
	defer func() {
		<-srvDone
		srv.Close()
	}()

	gate := make(chan struct{})
	blocked := make(chan struct{})
	readDone := make(chan struct{})
	audio := &gateReader{
		inner:    strings.NewReader(strings.Repeat("x", chunkSize*chunks)),
		gate:     gate,
		blocked:  blocked,
		readDone: readDone,
	}

	tr := newTestWhisper(t, srv.URL, audio)
	type result struct {
		text string
		err  error
	}
	done := make(chan result, 1)
	go func() {
		text, err := tr.Transcribe(context.Background(), 1)
		done <- result{text, err}
	}()

	// Пока сервер не получил ни одного байта, клиент застопорился на чтении —
	// отправка запроса уже идёт, данные не копятся в памяти.
	select {
	case <-blocked:
	case <-time.After(5 * time.Second):
		t.Fatal("клиент так и не начал читать аудио")
	}
	select {
	case r := <-done:
		t.Fatalf("Transcribe завершился до чтения файла: %v", r.err)
	default:
	}

	close(gate)

	res := <-done
	if res.err != nil {
		t.Fatalf("Transcribe: unexpected error: %v", res.err)
	}
	if res.text != "привет мир" {
		t.Errorf("неожиданный текст: %q", res.text)
	}
	select {
	case <-readDone:
	case <-time.After(5 * time.Second):
		t.Fatal("аудио не дочитано до конца")
	}
}
