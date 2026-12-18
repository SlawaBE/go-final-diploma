package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/SlawaBE/go-final-diploma/internal/model"
	"github.com/SlawaBE/go-final-diploma/internal/repository"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func newGetRequest(t *testing.T, pathID string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/meetings/"+pathID, nil)
	req.SetPathValue("id", pathID)
	return req
}

func Ptr[T any](v T) *T {
	return &v
}

func TestMeetingGetHandler_MethodNotAllowed(t *testing.T) {
	repo := new(MockMeetingRepository)
	h := NewMeetingGetHandler(repo)

	req := httptest.NewRequest(http.MethodPost, "/meetings/1", nil)
	req.SetPathValue("id", "1")
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	assert.Contains(t, rec.Body.String(), "Method not allowed")
	repo.AssertNotCalled(t, "GetByIDAndUser", mock.Anything, mock.Anything, mock.Anything)
}

func TestMeetingGetHandler_Unauthorized(t *testing.T) {
	repo := new(MockMeetingRepository)
	h := NewMeetingGetHandler(repo)

	req := newGetRequest(t, "1")
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Contains(t, rec.Body.String(), "Unauthorized")
	repo.AssertNotCalled(t, "GetByIDAndUser", mock.Anything, mock.Anything, mock.Anything)
}

func TestMeetingGetHandler_InvalidID(t *testing.T) {
	tests := []struct {
		name   string
		pathID string
	}{
		{"not a number", "abc"},
		{"negative", "-1"},
		{"empty", ""},
		{"float", "1.5"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := new(MockMeetingRepository)
			h := NewMeetingGetHandler(repo)

			req := withUserID(newGetRequest(t, tc.pathID), 42)
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusInternalServerError, rec.Code)
			assert.Contains(t, rec.Body.String(), "Error decoding id")
			repo.AssertNotCalled(t, "GetByIDAndUser", mock.Anything, mock.Anything, mock.Anything)
		})
	}
}

func TestMeetingGetHandler_NotFound(t *testing.T) {
	repo := new(MockMeetingRepository)
	repo.
		On("GetByIDAndUser", mock.Anything, uint64(1), uint64(42)).
		Return(nil, repository.ErrNotFound).
		Once()

	h := NewMeetingGetHandler(repo)

	req := withUserID(newGetRequest(t, "1"), 42)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Contains(t, rec.Body.String(), "Meeting not found")
	repo.AssertExpectations(t)
}

func TestMeetingGetHandler_RepositoryError(t *testing.T) {
	repo := new(MockMeetingRepository)
	repo.
		On("GetByIDAndUser", mock.Anything, uint64(1), uint64(42)).
		Return(nil, errors.New("db is down")).
		Once()

	h := NewMeetingGetHandler(repo)

	req := withUserID(newGetRequest(t, "1"), 42)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Contains(t, rec.Body.String(), "Error getting meeting")
	repo.AssertExpectations(t)
}

func TestMeetingGetHandler_Success(t *testing.T) {
	const (
		userID    = uint64(42)
		meetingID = uint64(7)
	)
	createdAt := time.Date(2024, 5, 1, 10, 30, 0, 0, time.UTC)
	updatedAt := time.Date(2024, 5, 2, 11, 45, 15, 0, time.UTC)

	description := "some description"
	errMsg := ""

	dbMeeting := model.MeetingEntity{
		ID:             meetingID,
		Title:          "Weekly sync",
		Description:    &description,
		AudioKey:       "audio/key.mp3",
		AudioSizeBytes: Ptr(int64(12345)),
		AudioDurationS: Ptr(int32(120)),
		Status:         model.MeetingStatusCompleted,
		ErrorMessage:   &errMsg,
		CreatedAt:      pgtype.Timestamptz{Time: createdAt, Valid: true},
		UpdatedAt:      pgtype.Timestamptz{Time: updatedAt, Valid: true},
	}

	repo := new(MockMeetingRepository)
	repo.
		On("GetByIDAndUser", mock.Anything, meetingID, userID).
		Return(&dbMeeting, nil).
		Once()

	h := NewMeetingGetHandler(repo)

	req := withUserID(newGetRequest(t, "7"), userID)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

	var resp model.MeetingGetResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))

	assert.Equal(t, meetingID, resp.ID)
	assert.Equal(t, "Weekly sync", resp.Title)
	require.NotNil(t, resp.Description)
	assert.Equal(t, description, *resp.Description)
	assert.Equal(t, "audio/key.mp3", resp.AudioKey)
	require.NotNil(t, resp.AudioSizeBytes)
	assert.Equal(t, int64(12345), *resp.AudioSizeBytes)
	require.NotNil(t, resp.AudioDurationS)
	assert.Equal(t, int32(120), *resp.AudioDurationS)
	assert.Equal(t, model.MeetingStatusCompleted, resp.Status)
	require.NotNil(t, resp.ErrorMessage)
	assert.Equal(t, errMsg, *resp.ErrorMessage)
	assert.Equal(t, createdAt.Format(time.RFC3339), resp.CreatedAt)
	assert.Equal(t, updatedAt.Format(time.RFC3339), resp.UpdatedAt)

	repo.AssertExpectations(t)
}

func TestMeetingGetHandler_ErrorStatuses(t *testing.T) {
	tests := []struct {
		name           string
		method         string
		withAuth       bool
		pathID         string
		setupMocks     func(repo *MockMeetingRepository)
		expectedStatus int
		expectedSubstr string
	}{
		{
			name:           "method not allowed",
			method:         http.MethodDelete,
			withAuth:       true,
			pathID:         "1",
			expectedStatus: http.StatusMethodNotAllowed,
			expectedSubstr: "Method not allowed",
		},
		{
			name:           "unauthorized",
			method:         http.MethodGet,
			withAuth:       false,
			pathID:         "1",
			expectedStatus: http.StatusUnauthorized,
			expectedSubstr: "Unauthorized",
		},
		{
			name:           "invalid id",
			method:         http.MethodGet,
			withAuth:       true,
			pathID:         "not-a-number",
			expectedStatus: http.StatusInternalServerError,
			expectedSubstr: "Error decoding id",
		},
		{
			name:     "not found",
			method:   http.MethodGet,
			withAuth: true,
			pathID:   "5",
			setupMocks: func(repo *MockMeetingRepository) {
				repo.On("GetByIDAndUser", mock.Anything, uint64(5), uint64(1)).
					Return(nil, repository.ErrNotFound).Once()
			},
			expectedStatus: http.StatusNotFound,
			expectedSubstr: "Meeting not found",
		},
		{
			name:     "repo error",
			method:   http.MethodGet,
			withAuth: true,
			pathID:   "5",
			setupMocks: func(repo *MockMeetingRepository) {
				repo.On("GetByIDAndUser", mock.Anything, uint64(5), uint64(1)).
					Return(nil, errors.New("db down")).Once()
			},
			expectedStatus: http.StatusInternalServerError,
			expectedSubstr: "Error getting meeting",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := new(MockMeetingRepository)
			if tc.setupMocks != nil {
				tc.setupMocks(repo)
			}
			h := NewMeetingGetHandler(repo)

			req := httptest.NewRequest(tc.method, "/meetings/"+tc.pathID, nil)
			req.SetPathValue("id", tc.pathID)
			if tc.withAuth {
				req = withUserID(req, 1)
			}

			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			assert.Equal(t, tc.expectedStatus, rec.Code, "body: %s", rec.Body.String())
			assert.Contains(t, rec.Body.String(), tc.expectedSubstr)

			repo.AssertExpectations(t)
		})
	}
}
