package client

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/SlawaBE/go-final-diploma/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegisterLoginSendsJSONAndCookie(t *testing.T) {
	var registered model.RegisterUserRequest
	var loggedIn model.LoginUserRequest
	cookieSet := false

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/user/register":
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
			require.NoError(t, json.NewDecoder(r.Body).Decode(&registered))
			http.SetCookie(w, &http.Cookie{Name: "token", Value: "jwt"})
			cookieSet = true
			w.WriteHeader(http.StatusOK)
		case "/api/user/login":
			require.NoError(t, json.NewDecoder(r.Body).Decode(&loggedIn))
			http.SetCookie(w, &http.Cookie{Name: "token", Value: "jwt"})
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c, err := New(server.URL)
	require.NoError(t, err)

	require.NoError(t, c.Register("alice", "secret"))
	assert.Equal(t, model.RegisterUserRequest{Login: "alice", Password: "secret"}, registered)
	assert.True(t, cookieSet)

	require.NoError(t, c.Login("alice", "secret"))
	assert.Equal(t, model.LoginUserRequest{Login: "alice", Password: "secret"}, loggedIn)
}

func TestCreateMeetingSendsMultipart(t *testing.T) {
	audio := filepath.Join(t.TempDir(), "audio.wav")
	require.NoError(t, os.WriteFile(audio, []byte("fake audio"), 0o600))

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseMultipartForm(1<<20))
		assert.Equal(t, "My meeting", r.FormValue("title"))
		assert.Equal(t, "desc", r.FormValue("description"))

		file, header, err := r.FormFile("file")
		require.NoError(t, err)
		defer file.Close()
		assert.Equal(t, "audio.wav", header.Filename)

		sent, err := io.ReadAll(file)
		require.NoError(t, err)
		assert.Equal(t, "fake audio", string(sent))

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(model.MeetingCreateResponse{ID: 42})
	}))
	defer server.Close()

	c, err := New(server.URL)
	require.NoError(t, err)

	id, err := c.CreateMeeting("My meeting", "desc", audio)
	require.NoError(t, err)
	assert.EqualValues(t, 42, id)
}

func TestListAndSearchMeetings(t *testing.T) {
	items := []model.MeetingItem{
		{ID: 1, Title: "First", Status: model.MeetingStatusCompleted, CreatedAt: "2026-01-01T00:00:00Z"},
		{ID: 2, Title: "Second", Status: model.MeetingStatusFailed, CreatedAt: "2026-01-02T00:00:00Z"},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/meeting/list":
			require.NoError(t, json.NewEncoder(w).Encode(items))
		case "/api/search":
			assert.Equal(t, "second", r.URL.Query().Get("query"))
			require.NoError(t, json.NewEncoder(w).Encode(items[1:]))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c, err := New(server.URL)
	require.NoError(t, err)

	list, err := c.ListMeetings()
	require.NoError(t, err)
	assert.Len(t, list, 2)

	found, err := c.SearchMeetings("second")
	require.NoError(t, err)
	assert.Len(t, found, 1)
	assert.EqualValues(t, 2, found[0].ID)
}

func TestGetSummaryNoContentAndReady(t *testing.T) {
	var summaryCalls int

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		summaryCalls++
		if summaryCalls == 1 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(model.MeetingGetSummaryResponse{Summary: "text", CreatedAt: "2026-01-01T00:00:00Z"})
	}))
	defer server.Close()

	c, err := New(server.URL)
	require.NoError(t, err)

	summary, err := c.GetSummary(1)
	require.NoError(t, err)
	assert.Nil(t, summary)

	summary, err = c.GetSummary(1)
	require.NoError(t, err)
	require.NotNil(t, summary)
	assert.Equal(t, "text", summary.Summary)
}

func TestErrorStatusMapping(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       string
		checkError func(t *testing.T, err error)
	}{
		{
			name:   "unauthorized",
			status: http.StatusUnauthorized,
			body:   "Unauthorized",
			checkError: func(t *testing.T, err error) {
				assert.ErrorContains(t, err, "unauthorized")
			},
		},
		{
			name:   "not found",
			status: http.StatusNotFound,
			body:   "Meeting not found",
			checkError: func(t *testing.T, err error) {
				assert.ErrorIs(t, err, ErrNotFound)
			},
		},
		{
			name:   "conflict",
			status: http.StatusConflict,
			body:   "",
			checkError: func(t *testing.T, err error) {
				assert.ErrorContains(t, err, "conflict")
			},
		},
		{
			name:   "server error",
			status: http.StatusInternalServerError,
			body:   "boom",
			checkError: func(t *testing.T, err error) {
				assert.ErrorContains(t, err, "unexpected status 500")
				assert.ErrorContains(t, err, "boom")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			c, err := New(server.URL)
			require.NoError(t, err)

			_, err = c.ListMeetings()
			require.Error(t, err)
			tt.checkError(t, err)
		})
	}
}

func TestNewInvalidAddress(t *testing.T) {
	_, err := New("://invalid")
	assert.Error(t, err)
}
