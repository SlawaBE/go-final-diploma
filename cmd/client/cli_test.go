package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/SlawaBE/go-final-diploma/internal/client"
	"github.com/SlawaBE/go-final-diploma/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func decodeBody(r *http.Request, target any) error {
	return json.NewDecoder(r.Body).Decode(target)
}

func writeFile(path string, data []byte) error {
	return os.WriteFile(path, data, 0o600)
}

func TestRunNoArgsPrintsUsage(t *testing.T) {
	var out bytes.Buffer

	application := &app{stdout: &out, stdin: strings.NewReader("")}
	require.NoError(t, application.run(nil))

	assert.Contains(t, out.String(), "Usage:")
	assert.Contains(t, out.String(), "start")
	assert.Contains(t, out.String(), "load")
}

func TestRunUnknownCommand(t *testing.T) {
	var out bytes.Buffer

	application := &app{stdout: &out, stdin: strings.NewReader("")}
	err := application.run([]string{"nope"})

	assert.ErrorContains(t, err, "unknown command")
	assert.Contains(t, out.String(), "Usage:")
}

func TestRunRequiresCredentials(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"list", []string{"list"}},
		{"get", []string{"get", "1"}},
		{"find", []string{"find", "x"}},
		{"retry", []string{"retry", "1"}},
		{"load", []string{"load", "f", "t", "d"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("CLI_LOGIN", "")
			t.Setenv("CLI_PASSWORD", "")

			application := &app{stdout: &bytes.Buffer{}, stdin: strings.NewReader("")}
			err := application.run(tt.args)

			assert.ErrorContains(t, err, "CLI_LOGIN")
		})
	}
}

func TestRunStartReadsLoginAndPassword(t *testing.T) {
	var registerBody model.RegisterUserRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/user/register":
			require.NoError(t, decodeBody(r, &registerBody))
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	var out bytes.Buffer
	application := &app{
		newClient:  client.New,
		stdout:     &out,
		stdin:      strings.NewReader("alice\n"),
		serverAddr: server.URL,
		readSecret: func(string) ([]byte, error) { return []byte("secret"), nil },
	}

	require.NoError(t, application.run([]string{"start"}))

	assert.Equal(t, model.RegisterUserRequest{Login: "alice", Password: "secret"}, registerBody)
	assert.Contains(t, out.String(), "Registration succeeded.")
}

func TestRunStartRejectsExistingLogin(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/user/register" {
			w.WriteHeader(http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	application := &app{
		newClient:  client.New,
		stdout:     &bytes.Buffer{},
		stdin:      strings.NewReader("alice\n"),
		serverAddr: server.URL,
		readSecret: func(string) ([]byte, error) { return []byte("secret"), nil },
	}

	err := application.run([]string{"start"})
	assert.ErrorContains(t, err, "already registered")
}

func TestRunListPrintsMeetings(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/user/login":
			w.WriteHeader(http.StatusOK)
		case "/api/meeting/list":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"id":1,"title":"First","status":"completed","created_at":"2026-01-01T00:00:00Z"},` +
				`{"id":2,"title":"Second","status":"failed","error_message":"boom","created_at":"2026-01-02T00:00:00Z"}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	t.Setenv("CLI_LOGIN", "alice")
	t.Setenv("CLI_PASSWORD", "secret")

	var out bytes.Buffer
	application := &app{
		newClient:  client.New,
		stdout:     &out,
		stdin:      strings.NewReader(""),
		serverAddr: server.URL,
		readSecret: func(string) ([]byte, error) { return nil, errors.New("not used") },
	}

	require.NoError(t, application.run([]string{"list"}))

	assert.Contains(t, out.String(), "1\tcompleted\tFirst")
	assert.Contains(t, out.String(), "error: boom")
}

func TestRunGetPrintsSummaryWhenReady(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/user/login":
			w.WriteHeader(http.StatusOK)
		case "/api/meeting/1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":1,"title":"T","status":"completed","created_at":"c","updated_at":"u"}`))
		case "/api/meeting/1/summary":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"summary":"the summary","created_at":"2026-01-01T00:00:00Z"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	t.Setenv("CLI_LOGIN", "alice")
	t.Setenv("CLI_PASSWORD", "secret")

	var out bytes.Buffer
	application := &app{
		newClient:  client.New,
		stdout:     &out,
		stdin:      strings.NewReader(""),
		serverAddr: server.URL,
	}

	require.NoError(t, application.run([]string{"get", "1"}))

	assert.Contains(t, out.String(), "Title:       T")
	assert.Contains(t, out.String(), "the summary")
}

func TestRunGetSummaryNotReady(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/user/login":
			w.WriteHeader(http.StatusOK)
		case "/api/meeting/1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":1,"title":"T","status":"processing","created_at":"c","updated_at":"u"}`))
		case "/api/meeting/1/summary":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	t.Setenv("CLI_LOGIN", "alice")
	t.Setenv("CLI_PASSWORD", "secret")

	var out bytes.Buffer
	application := &app{
		newClient:  client.New,
		stdout:     &out,
		stdin:      strings.NewReader(""),
		serverAddr: server.URL,
	}

	require.NoError(t, application.run([]string{"get", "1"}))

	assert.Contains(t, out.String(), "Summary: not ready yet")
}

func TestRunLoadAndRetry(t *testing.T) {
	var createCalls, retryCalls int

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/user/login":
			w.WriteHeader(http.StatusOK)
		case "/api/meeting/create":
			createCalls++
			require.NoError(t, r.ParseMultipartForm(1<<20))
			assert.Equal(t, "Title", r.FormValue("title"))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":7}`))
		case "/api/meeting/7/retry":
			retryCalls++
			assert.Equal(t, "transcribe", r.URL.Query().Get("stage"))
			w.WriteHeader(http.StatusAccepted)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	audio := t.TempDir() + "/audio.wav"
	require.NoError(t, writeFile(audio, []byte("data")))

	t.Setenv("CLI_LOGIN", "alice")
	t.Setenv("CLI_PASSWORD", "secret")

	var out bytes.Buffer
	application := &app{
		newClient:  client.New,
		stdout:     &out,
		stdin:      strings.NewReader(""),
		serverAddr: server.URL,
	}

	require.NoError(t, application.run([]string{"load", audio, "Title", "Description"}))
	assert.Contains(t, out.String(), "id=7")

	require.NoError(t, application.run([]string{"retry", "7"}))
	assert.Contains(t, out.String(), "Retry accepted")
	assert.Equal(t, 1, createCalls)
	assert.Equal(t, 1, retryCalls)
}

func TestParseID(t *testing.T) {
	id, err := parseID("42")
	require.NoError(t, err)
	assert.EqualValues(t, 42, id)

	_, err = parseID("abc")
	assert.Error(t, err)
}
