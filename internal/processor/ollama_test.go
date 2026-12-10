package processor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/SlawaBE/go-final-diploma/internal/model"
)

const ollamaTestResponse = `{"model":"test","message":{"role":"assistant","content":"выжимка"},"done":true}`

type stubMeetingContent struct {
	transcript   *model.MeetingTranscriptEntity
	transcriptEr error
	title        string
	description  *string
	metaErr      error
}

func (s *stubMeetingContent) GetTranscriptByMeeting(context.Context, uint64) (*model.MeetingTranscriptEntity, error) {
	return s.transcript, s.transcriptEr
}

func (s *stubMeetingContent) GetMeetingMetaByID(context.Context, uint64) (string, *string, error) {
	return s.title, s.description, s.metaErr
}

func newTestOllama(t *testing.T, server string, src *stubMeetingContent) *OllamaSummarizer {
	t.Helper()
	sum := NewOllamaSummarizer(src, server, "test-model")
	sum.backoff = time.Millisecond
	return sum
}

func transcriptEntity(text string) *model.MeetingTranscriptEntity {
	return &model.MeetingTranscriptEntity{MeetingID: 42, FullText: text}
}

func TestOllamaSummarizer_Success(t *testing.T) {
	var (
		gotPath     string
		gotRequest  ollamaChatRequest
		contentType string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		contentType = r.Header.Get("Content-Type")
		if err := json.NewDecoder(r.Body).Decode(&gotRequest); err != nil {
			t.Errorf("разбор тела запроса: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(ollamaTestResponse))
	}))
	defer srv.Close()

	description := "обсудить план релиза"
	src := &stubMeetingContent{
		transcript:  transcriptEntity("реплика раз реплика два"),
		title:       "Планёрка",
		description: &description,
	}

	summary, err := newTestOllama(t, srv.URL, src).Summarize(context.Background(), 42)
	if err != nil {
		t.Fatalf("Summarize: unexpected error: %v", err)
	}
	if summary != "выжимка" {
		t.Errorf("ожидалась %q, получен %q", "выжимка", summary)
	}
	if gotPath != ollamaChatPath {
		t.Errorf("ожидался путь %q, получен %q", ollamaChatPath, gotPath)
	}
	if contentType != "application/json" {
		t.Errorf("ожидался application/json, получен %q", contentType)
	}
	if gotRequest.Model != "test-model" || gotRequest.Stream {
		t.Errorf("неожиданные поля запроса: %+v", gotRequest)
	}
	if len(gotRequest.Messages) != 2 {
		t.Fatalf("ожидалось 2 сообщения, получено %d", len(gotRequest.Messages))
	}
	if gotRequest.Messages[0].Role != "system" || gotRequest.Messages[0].Content != ollamaSystemPrompt {
		t.Errorf("неожиданное системное сообщение: %+v", gotRequest.Messages[0])
	}
	user := gotRequest.Messages[1]
	if user.Role != "user" {
		t.Errorf("ожидалась роль user, получена %q", user.Role)
	}
	for _, want := range []string{"Планёрка", description, "реплика раз реплика два"} {
		if !strings.Contains(user.Content, want) {
			t.Errorf("пользовательское сообщение не содержит %q: %q", want, user.Content)
		}
	}
}

func TestOllamaSummarizer_EmptyDescriptionOmitted(t *testing.T) {
	var userContent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req ollamaChatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		userContent = req.Messages[1].Content
		_, _ = w.Write([]byte(ollamaTestResponse))
	}))
	defer srv.Close()

	src := &stubMeetingContent{
		transcript:  transcriptEntity("текст"),
		title:       "Встреча",
		description: nil,
	}

	if _, err := newTestOllama(t, srv.URL, src).Summarize(context.Background(), 42); err != nil {
		t.Fatalf("Summarize: unexpected error: %v", err)
	}
	if strings.Contains(userContent, "Описание встречи") {
		t.Errorf("пустое описание попало в промпт: %q", userContent)
	}
}

func TestOllamaSummarizer_EmptyTitleOmitted(t *testing.T) {
	var userContent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req ollamaChatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		userContent = req.Messages[1].Content
		_, _ = w.Write([]byte(ollamaTestResponse))
	}))
	defer srv.Close()

	src := &stubMeetingContent{
		transcript: transcriptEntity("текст"),
		title:      "",
	}

	if _, err := newTestOllama(t, srv.URL, src).Summarize(context.Background(), 42); err != nil {
		t.Fatalf("Summarize: unexpected error: %v", err)
	}
	if strings.Contains(userContent, "Заголовок встречи") {
		t.Errorf("пустой заголовок попал в промпт: %q", userContent)
	}
}

func TestOllamaSummarizer_RetriesOnFailure(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(ollamaTestResponse))
	}))
	defer srv.Close()

	src := &stubMeetingContent{transcript: transcriptEntity("текст"), title: "t"}
	summary, err := newTestOllama(t, srv.URL, src).Summarize(context.Background(), 1)
	if err != nil {
		t.Fatalf("Summarize: unexpected error: %v", err)
	}
	if summary != "выжимка" {
		t.Errorf("неожиданный текст: %q", summary)
	}
	if calls != 3 {
		t.Errorf("ожидалось 3 запроса, получено %d", calls)
	}
}

func TestOllamaSummarizer_GivesUpAfterAttempts(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	src := &stubMeetingContent{transcript: transcriptEntity("текст"), title: "t"}
	sum := newTestOllama(t, srv.URL, src)
	if _, err := sum.Summarize(context.Background(), 1); err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if calls != sum.attempts {
		t.Errorf("ожидалось %d запросов, получено %d", sum.attempts, calls)
	}
}

func TestOllamaSummarizer_MissingTranscript(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		_, _ = w.Write([]byte(ollamaTestResponse))
	}))
	defer srv.Close()

	for _, src := range []*stubMeetingContent{
		{transcript: nil, title: "t"},
		{transcript: transcriptEntity(""), title: "t"},
		{transcript: nil, transcriptEr: errors.New("db down"), title: "t"},
	} {
		if _, err := newTestOllama(t, srv.URL, src).Summarize(context.Background(), 1); err == nil {
			t.Fatal("ожидалась ошибка")
		}
	}
	if called {
		t.Fatal("HTTP-запрос ушёл без транскрипции")
	}
}

func TestOllamaSummarizer_MissingMeta(t *testing.T) {
	src := &stubMeetingContent{transcript: transcriptEntity("текст"), metaErr: errors.New("db down")}
	if _, err := newTestOllama(t, "http://unused", src).Summarize(context.Background(), 1); err == nil {
		t.Fatal("ожидалась ошибка")
	}
}

func TestOllamaSummarizer_EmptyContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"message":{"role":"assistant","content":"  "}}`))
	}))
	defer srv.Close()

	src := &stubMeetingContent{transcript: transcriptEntity("текст"), title: "t"}
	if _, err := newTestOllama(t, srv.URL, src).Summarize(context.Background(), 1); err == nil {
		t.Fatal("ожидалась ошибка")
	}
}

// TestOllamaSummarizer_RequestTimeout: зависший сервер обрывается
// таймаутом одного запроса, Summarize не висит после всех попыток.
func TestOllamaSummarizer_RequestTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-release
		_, _ = w.Write([]byte(ollamaTestResponse))
	}))
	defer func() {
		close(release)
		srv.Close()
	}()

	src := &stubMeetingContent{transcript: transcriptEntity("текст"), title: "t"}
	sum := newTestOllama(t, srv.URL, src)
	sum.reqTimeout = 50 * time.Millisecond

	done := make(chan error, 1)
	go func() {
		_, err := sum.Summarize(context.Background(), 1)
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("ожидалась ошибка таймаута")
		}
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("ожидалась DeadlineExceeded, получено: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Summarize завис при зависшем сервере")
	}
}

func TestOllamaSummarizer_BuildUserPrompt(t *testing.T) {
	desc := "цель встречи"
	prompt := buildUserPrompt("Планёрка", &desc, "реплики")
	for _, want := range []string{"Заголовок встречи: Планёрка", "Описание встречи: цель встречи", "реплики"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("промпт не содержит %q: %q", want, prompt)
		}
	}
}
