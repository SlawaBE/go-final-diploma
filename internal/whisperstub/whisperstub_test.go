package whisperstub

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const testText = "привет, это тестовая транскрипция"

func newTestHandler(opts Options) http.Handler {
	opts.Text = testText
	opts.Delay = 0
	return NewHandler(opts)
}

func inferenceRequest(t *testing.T, fields map[string]string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "audio.wav")
	require.NoError(t, err)
	_, err = part.Write([]byte("RIFFfake-wav-data"))
	require.NoError(t, err)
	for key, value := range fields {
		require.NoError(t, writer.WriteField(key, value))
	}
	require.NoError(t, writer.Close())

	req := httptest.NewRequest(http.MethodPost, "/inference", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestHandler(Options{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "OK", rec.Body.String())
}

func TestInferenceMissingFile(t *testing.T) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	require.NoError(t, writer.WriteField("language", "ru"))
	require.NoError(t, writer.Close())

	req := httptest.NewRequest(http.MethodPost, "/inference", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	rec := httptest.NewRecorder()
	newTestHandler(Options{}).ServeHTTP(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestInferenceTextFormat(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestHandler(Options{}).ServeHTTP(rec, inferenceRequest(t, map[string]string{
		"response_format": "text",
	}))

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, testText, rec.Body.String())
}

func TestInferenceDefaultFormatIsJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestHandler(Options{}).ServeHTTP(rec, inferenceRequest(t, nil))

	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Header().Get("Content-Type"), "application/json")

	var payload map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	result, ok := payload["result"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "transcribe", result["task"])
	require.Equal(t, "ru", result["language"])
	transcription, ok := result["transcription"].([]any)
	require.True(t, ok)
	require.Len(t, transcription, 1)
}

func TestInferenceJSONTranslate(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestHandler(Options{}).ServeHTTP(rec, inferenceRequest(t, map[string]string{
		"translate": "1",
	}))

	require.Equal(t, http.StatusOK, rec.Code)

	var payload map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	result := payload["result"].(map[string]any)
	require.Equal(t, "translate", result["task"])
	require.Equal(t, "en", result["language"])
	require.Equal(t, testText, result["text"])
}

func TestInferenceCustomLanguage(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestHandler(Options{}).ServeHTTP(rec, inferenceRequest(t, map[string]string{
		"language": "en",
	}))

	var payload map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	result := payload["result"].(map[string]any)
	require.Equal(t, "en", result["language"])
}

func TestInferenceVerboseJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestHandler(Options{}).ServeHTTP(rec, inferenceRequest(t, map[string]string{
		"response_format": "verbose_json",
	}))

	require.Equal(t, http.StatusOK, rec.Code)

	var payload map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	require.Equal(t, testText, payload["text"])
	segments, ok := payload["segments"].([]any)
	require.True(t, ok)
	require.Len(t, segments, 1)
}

func TestInferenceSRT(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestHandler(Options{}).ServeHTTP(rec, inferenceRequest(t, map[string]string{
		"response_format": "srt",
	}))

	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	require.True(t, strings.HasPrefix(body, "1\n00:00:00,000 --> 00:00:02,500\n"))
	require.Contains(t, body, testText)
}

func TestInferenceVTT(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestHandler(Options{}).ServeHTTP(rec, inferenceRequest(t, map[string]string{
		"response_format": "vtt",
	}))

	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	require.True(t, strings.HasPrefix(body, "WEBVTT\n\n00:00:00.000 --> 00:00:02.500\n"))
	require.Contains(t, body, testText)
}

func TestInferenceUnknownFormat(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestHandler(Options{}).ServeHTTP(rec, inferenceRequest(t, map[string]string{
		"response_format": "xml",
	}))

	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestInferenceDelay(t *testing.T) {
	opts := Options{Text: testText, Delay: 50 * time.Millisecond}
	start := time.Now()
	rec := httptest.NewRecorder()
	NewHandler(opts).ServeHTTP(rec, inferenceRequest(t, nil))

	require.Equal(t, http.StatusOK, rec.Code)
	require.GreaterOrEqual(t, time.Since(start), 50*time.Millisecond)
}

func TestInferenceDelayCancelledByContext(t *testing.T) {
	opts := Options{Text: testText, Delay: time.Minute}
	ctx, cancel := context.WithCancel(context.Background())

	req := inferenceRequest(t, nil).WithContext(ctx)
	go cancel()

	rec := httptest.NewRecorder()
	NewHandler(opts).ServeHTTP(rec, req)

	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
}

func TestOptionsDefaults(t *testing.T) {
	opts := Options{}.withDefaults()
	require.NotEmpty(t, opts.Text)
	require.Equal(t, "ru", opts.Language)
}

func TestSleepCtxZero(t *testing.T) {
	require.True(t, sleepCtx(context.Background(), 0))
}
