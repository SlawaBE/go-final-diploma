package ollamastub

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const testSummary = "привет, это тестовая выжимка"

func newTestHandler(opts Options) http.Handler {
	opts.Summary = testSummary
	opts.Delay = 0
	return NewHandler(opts)
}

func newChatRequest(t *testing.T, payload string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/chat", bytes.NewReader([]byte(payload)))
	req.Header.Set("Content-Type", "application/json")
	return req
}

const validChatPayload = `{"model":"test-model","messages":[{"role":"system","content":"system"},{"role":"user","content":"транскрипция"}],"stream":false}`

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestHandler(Options{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "OK", rec.Body.String())
}

func TestChatSuccess(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestHandler(Options{}).ServeHTTP(rec, newChatRequest(t, validChatPayload))

	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Header().Get("Content-Type"), "application/json")

	var payload chatResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	require.Equal(t, "test-model", payload.Model)
	require.True(t, payload.Done)
	require.Equal(t, "assistant", payload.Message.Role)
	require.Equal(t, testSummary, payload.Message.Content)
}

func TestChatDefaultModel(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestHandler(Options{}).ServeHTTP(rec, newChatRequest(t,
		`{"messages":[{"role":"user","content":"транскрипция"}]}`))

	require.Equal(t, http.StatusOK, rec.Code)

	var payload chatResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	require.Equal(t, "stub-model", payload.Model)
}

func TestChatInvalidJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestHandler(Options{}).ServeHTTP(rec, newChatRequest(t, `{not json`))

	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestChatMissingMessages(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestHandler(Options{}).ServeHTTP(rec, newChatRequest(t, `{"model":"test-model"}`))

	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestChatStreamingNotSupported(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestHandler(Options{}).ServeHTTP(rec, newChatRequest(t,
		`{"model":"test-model","messages":[{"role":"user","content":"текст"}],"stream":true}`))

	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestChatCustomSummary(t *testing.T) {
	opts := Options{Summary: "своя выжимка", Delay: 0}
	rec := httptest.NewRecorder()
	NewHandler(opts).ServeHTTP(rec, newChatRequest(t, validChatPayload))

	require.Equal(t, http.StatusOK, rec.Code)

	var payload chatResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload))
	require.Equal(t, "своя выжимка", payload.Message.Content)
}

func TestChatDelay(t *testing.T) {
	opts := Options{Summary: testSummary, Delay: 50 * time.Millisecond}
	start := time.Now()
	rec := httptest.NewRecorder()
	NewHandler(opts).ServeHTTP(rec, newChatRequest(t, validChatPayload))

	require.Equal(t, http.StatusOK, rec.Code)
	require.GreaterOrEqual(t, time.Since(start), 50*time.Millisecond)
}

func TestChatDelayCancelledByContext(t *testing.T) {
	opts := Options{Summary: testSummary, Delay: time.Minute}
	ctx, cancel := context.WithCancel(context.Background())

	req := newChatRequest(t, validChatPayload).WithContext(ctx)
	go cancel()

	rec := httptest.NewRecorder()
	NewHandler(opts).ServeHTTP(rec, req)

	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
}

func TestOptionsDefaults(t *testing.T) {
	opts := Options{}.withDefaults()
	require.NotEmpty(t, opts.Summary)
	require.Equal(t, "stub-model", opts.Model)
}

func TestSleepCtxZero(t *testing.T) {
	require.True(t, sleepCtx(context.Background(), 0))
}
