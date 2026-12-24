//go:build integration

package integration_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/SlawaBE/go-final-diploma/internal/config"
	"github.com/SlawaBE/go-final-diploma/internal/db"
	"github.com/SlawaBE/go-final-diploma/internal/model"
	"github.com/SlawaBE/go-final-diploma/internal/ollamastub"
	"github.com/SlawaBE/go-final-diploma/internal/server"
	"github.com/SlawaBE/go-final-diploma/internal/whisperstub"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	testServerURL string
	testDB        *sql.DB
)

func TestMain(m *testing.M) {
	dbURI := os.Getenv("DATABASE_URI")
	if dbURI == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URI is required for integration tests")
		os.Exit(1)
	}

	var err error
	testDB, err = db.NewDB(dbURI)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open db: %v\n", err)
		os.Exit(1)
	}
	defer testDB.Close()

	// Whisper stub
	whisperStub := httptest.NewServer(whisperstub.NewHandler(whisperstub.Options{
		Text: "Тестовая транскрипция интеграционного теста.",
	}))
	defer whisperStub.Close()

	// Ollama stub
	ollamaStub := httptest.NewServer(ollamastub.NewHandler(ollamastub.Options{
		Summary: "Тестовая выжимка интеграционного теста.",
		Model:   "stub-model",
	}))
	defer ollamaStub.Close()

	// Временное хранилище
	storageDir, err := os.MkdirTemp("", "integration-storage-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create temp storage: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(storageDir)

	// Свободный порт
	addr, err := freeAddr()
	if err != nil {
		fmt.Fprintf(os.Stderr, "find free port: %v\n", err)
		os.Exit(1)
	}

	cfg := config.Config{
		ServerAddress:    addr,
		DatabaseURI:      dbURI,
		JWTSecret:        "integration-test-secret",
		LogLevel:         "error",
		LocalStoragePath: storageDir,
		WorkersCount:     2,
		QueueSize:        16,
		MaxUploadBytes:   100 << 20,
		WhisperURL:       whisperStub.URL,
		OllamaURL:        ollamaStub.URL,
		OllamaModel:      "stub-model",
	}

	app := server.NewApp(cfg)

	runDone := make(chan error, 1)
	go func() {
		runDone <- app.Run(cfg)
	}()

	testServerURL = "http://" + addr

	// Ждём готовности сервера
	if err := waitReady(addr, 5*time.Second); err != nil {
		fmt.Fprintf(os.Stderr, "server did not start: %v\n", err)
		os.Exit(1)
	}

	code := m.Run()

	// Останавливаем сервер через SIGTERM
	proc, _ := os.FindProcess(os.Getpid())
	proc.Signal(syscall.SIGTERM)

	select {
	case err := <-runDone:
		if err != nil && err.Error() != "" {
			fmt.Fprintf(os.Stderr, "server run error: %v\n", err)
		}
	case <-time.After(15 * time.Second):
		fmt.Fprintln(os.Stderr, "server did not shut down in time")
	}

	// Откат миграций
	if err := db.RunMigrationsDown(testDB, dbURI); err != nil {
		fmt.Fprintf(os.Stderr, "rollback migrations: %v\n", err)
	}

	os.Exit(code)
}

// registerAndLogin регистрирует нового пользователя и возвращает значение cookie "token".
func registerAndLogin(t *testing.T) string {
	t.Helper()
	login := "user_" + sanitize(t.Name())
	password := "password123"

	body, _ := json.Marshal(model.RegisterUserRequest{Login: login, Password: password})
	req, err := http.NewRequest(http.MethodPost, testServerURL+"/api/user/register", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode, "register failed")

	loginBody, _ := json.Marshal(model.LoginUserRequest{Login: login, Password: password})
	req2, _ := http.NewRequest(http.MethodPost, testServerURL+"/api/user/login", bytes.NewReader(loginBody))
	require.NoError(t, err)
	req2.Header.Set("Content-Type", "application/json")

	resp2, err := http.DefaultClient.Do(req2)
	require.NoError(t, err)
	defer resp2.Body.Close()
	require.Equal(t, http.StatusOK, resp2.StatusCode, "login failed")

	return extractTokenCookie(t, resp2)
}

// createMeeting создаёт встречу через API и возвращает её ID.
func createMeeting(t *testing.T, token, title, description string) uint64 {
	t.Helper()

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("title", title)
	mw.WriteField("description", description)
	fw, err := mw.CreateFormFile("file", "test.wav")
	require.NoError(t, err)
	fw.Write([]byte("fake audio content"))
	mw.Close()

	req, err := http.NewRequest(http.MethodPost, testServerURL+"/api/meeting/create", &buf)
	require.NoError(t, err)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "token", Value: token})

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode, "create meeting failed")

	var result model.MeetingCreateResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&result))
	require.NotZero(t, result.ID)
	return result.ID
}

// waitForStatus опрашивает GET /api/meeting/{id} и ждёт статуса expectedStatus.
func waitForStatus(t *testing.T, token string, meetingID uint64, expected model.MeetingStatus) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		req, _ := http.NewRequest(http.MethodGet,
			fmt.Sprintf("%s/api/meeting/%d", testServerURL, meetingID), nil)
		req.AddCookie(&http.Cookie{Name: "token", Value: token})

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			time.Sleep(200 * time.Millisecond)
			continue
		}
		var meeting model.MeetingGetResponse
		json.NewDecoder(resp.Body).Decode(&meeting)
		resp.Body.Close()

		if meeting.Status == expected {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	assert.Fail(t, fmt.Sprintf("meeting %d did not reach status %q in time", meetingID, expected))
}

func extractTokenCookie(t *testing.T, resp *http.Response) string {
	t.Helper()
	for _, c := range resp.Cookies() {
		if c.Name == "token" {
			return c.Value
		}
	}
	t.Fatal("token cookie not found in response")
	return ""
}

func sanitize(s string) string {
	r := strings.NewReplacer("/", "_", " ", "_", ".", "_")
	return r.Replace(s)
}

func urlEncode(s string) string {
	return url.QueryEscape(s)
}

// freeAddr находит свободный TCP-порт и возвращает "host:port".
func freeAddr() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	addr := l.Addr().String()
	l.Close()
	return addr, nil
}

// waitReady опрашивает TCP-порт до готовности или таймаута.
func waitReady(addr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			conn.Close()
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("server at %s did not become ready in %v", addr, timeout)
}
