package processor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/SlawaBE/go-final-diploma/internal/logger"
)

const (
	whisperInferencePath = "/inference"
	whisperAttempts      = 3
	whisperRetryBackoff  = time.Second
	maxTranscriptSize    = 32 << 20
)

// audioKeySource отдаёт ключ аудиофайла встречи.
type audioKeySource interface {
	GetAudioKeyByID(ctx context.Context, id uint64) (string, error)
}

// audioLoader открывает файл по ключу для потокового чтения.
type audioLoader interface {
	Load(key string) (io.ReadCloser, error)
}

// WhisperTranscriber отправляет аудио на инстанс whisper.cpp server (POST /inference).
// Файл не буферизуется в память целиком: аудио копируется потоково
// из io.Reader в тело multipart-запроса.
type WhisperTranscriber struct {
	repo     audioKeySource
	storage  audioLoader
	server   string
	client   *http.Client
	attempts int
	backoff  time.Duration
}

func NewWhisperTranscriber(repo audioKeySource, storage audioLoader, serverURL string) *WhisperTranscriber {
	return &WhisperTranscriber{
		repo:     repo,
		storage:  storage,
		server:   strings.TrimRight(serverURL, "/"),
		client:   &http.Client{},
		attempts: whisperAttempts,
		backoff:  whisperRetryBackoff,
	}
}

// logClose логирует ошибку Close/CloseWithError. Уровень Debug: часть ошибок
// закрытия ожидаема (например, повторное закрытие pipe при отмене контекста).
func logClose(op string, err error) {
	if err != nil {
		logger.Log.Debug("close failed", "op", op, logger.Err(err))
	}
}

// whisperInferenceResponse — ответ whisper.cpp server на response_format=json:
type whisperInferenceResponse struct {
	Text     string            `json:"text"`    
}

func (t *WhisperTranscriber) Transcribe(ctx context.Context, meetingID uint64) (string, error) {
	audioKey, err := t.repo.GetAudioKeyByID(ctx, meetingID)
	if err != nil {
		return "", fmt.Errorf("get audio key: %w", err)
	}

	var lastErr error
	for attempt := 1; attempt <= t.attempts; attempt++ {
		if attempt > 1 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(t.backoff):
			}
		}

		audio, err := t.storage.Load(audioKey)
		if err != nil {
			return "", fmt.Errorf("load audio %q: %w", audioKey, err)
		}

		text, err := t.infer(ctx, audioKey, audio)
		if closeErr := audio.Close(); closeErr != nil {
			logger.Log.Warn(
				"close audio file",
				slog.Uint64("meetingID", meetingID),
				logger.Err(closeErr),
			)
		}
		if err == nil {
			return text, nil
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}

		lastErr = err
		logger.Log.Warn(
			"whisper inference failed",
			slog.Uint64("meetingID", meetingID),
			"attempt", attempt,
			logger.Err(err),
		)
	}

	return "", fmt.Errorf("transcribe meeting %d: %w", meetingID, lastErr)
}

// infer выполняет один запрос к whisper-серверу.
func (t *WhisperTranscriber) infer(ctx context.Context, audioKey string, audio io.Reader) (string, error) {
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)

	mwDone := make(chan error, 1)
	go func() {
		err := writeWhisperForm(mw, audioKey, audio)
		if err == nil {
			err = mw.Close()
		}
		// Разблокируем writer на случай ошибки: иначе он может навсегда
		// зависнуть на записи в pipe, если сервер перестал читать тело.
		logClose("whisper form pipe", pw.CloseWithError(err))
		mwDone <- err
	}()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.server+whisperInferencePath, pr)
	if err != nil {
		logClose("whisper request pipe", pw.CloseWithError(err))
		<-mwDone
		return "", err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())

	// Контекст отмены должен разблокировать и ожидание записи формы:
	// если сервер перестал читать тело, writeWhisperForm висит на pipe
	// и без внешнего прерывания не завершится.
	waitDone := make(chan error, 1)
	go func() {
		select {
		case err := <-mwDone:
			waitDone <- err
		case <-ctx.Done():
			logClose("whisper cancel pipe", pw.CloseWithError(ctx.Err()))
			waitDone <- ctx.Err()
		}
	}()

	resp, err := t.client.Do(req)
	if err != nil {
		logClose("whisper request pipe", pw.CloseWithError(err))
		<-waitDone
		return "", err
	}

	// Заголовки ответа получены: обработчик сервера либо уже читает тело,
	// либо ответил с ошибкой. В обоих случаях ждём завершения записи формы:
	// ошибка записи означает, что тело не было отправлено до конца,
	// и повтор запроса безопасен.
	writeErr := <-waitDone

	if resp.StatusCode != http.StatusOK {
		logClose("whisper response body", resp.Body.Close())
		return "", fmt.Errorf("whisper server returned status %d", resp.StatusCode)
	}
	defer func() {
		logClose("whisper response body", resp.Body.Close())
	}()

	if writeErr != nil {
		return "", writeErr
	}

	return decodeInferenceResponse(resp.Body)
}

// writeWhisperForm пишет multipart-форму whisper.cpp server,
// копируя аудио потоково без буферизации целиком.
func writeWhisperForm(mw *multipart.Writer, audioKey string, audio io.Reader) error {
	if err := mw.WriteField("temperature", "0"); err != nil {
		return err
	}
	if err := mw.WriteField("response_format", "json"); err != nil {
		return err
	}

	file, err := mw.CreateFormFile("file", audioKey)
	if err != nil {
		return err
	}
	if _, err = io.Copy(file, audio); err != nil {
		return err
	}

	return nil
}

func decodeInferenceResponse(body io.Reader) (string, error) {
	var decoded whisperInferenceResponse
	if err := json.NewDecoder(io.LimitReader(body, maxTranscriptSize)).Decode(&decoded); err != nil {
		return "", fmt.Errorf("decode whisper response: %w", err)
	}

	if decoded.Text == "" {
		return "", errors.New("empty whisper response")
	}

	return decoded.Text, nil
}
