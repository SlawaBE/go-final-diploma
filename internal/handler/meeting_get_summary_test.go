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

func newGetSummaryRequest(t *testing.T, pathID string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/meetings/"+pathID+"/summary", nil)
	req.SetPathValue("id", pathID)
	return req
}

func TestMeetingGetSummaryHandler_MethodNotAllowed(t *testing.T) {
	repo := new(MockMeetingRepository)
	h := NewMeetingGetSummaryHandler(repo)

	req := httptest.NewRequest(http.MethodPost, "/meetings/1/summary", nil)
	req.SetPathValue("id", "1")
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	assert.Contains(t, rec.Body.String(), "Method not allowed")
	repo.AssertNotCalled(t, "GetSummaryByMeetingAndUser", mock.Anything, mock.Anything, mock.Anything)
}

func TestMeetingGetSummaryHandler_Unauthorized(t *testing.T) {
	repo := new(MockMeetingRepository)
	h := NewMeetingGetSummaryHandler(repo)

	req := newGetSummaryRequest(t, "1")
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Contains(t, rec.Body.String(), "Unauthorized")
	repo.AssertNotCalled(t, "GetSummaryByMeetingAndUser", mock.Anything, mock.Anything, mock.Anything)
}

func TestMeetingGetSummaryHandler_InvalidID(t *testing.T) {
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
			h := NewMeetingGetSummaryHandler(repo)

			req := withUserID(newGetSummaryRequest(t, tc.pathID), 42)
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusInternalServerError, rec.Code)
			assert.Contains(t, rec.Body.String(), "Error decoding id")
			repo.AssertNotCalled(t, "GetSummaryByMeetingAndUser", mock.Anything, mock.Anything, mock.Anything)
		})
	}
}

func TestMeetingGetSummaryHandler_NotFound(t *testing.T) {
	repo := new(MockMeetingRepository)
	repo.
		On("GetSummaryByMeetingAndUser", mock.Anything, uint64(1), uint64(42)).
		Return(nil, repository.ErrNotFound).
		Once()

	h := NewMeetingGetSummaryHandler(repo)

	req := withUserID(newGetSummaryRequest(t, "1"), 42)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Contains(t, rec.Body.String(), "Summary not found")
	repo.AssertExpectations(t)
}

func TestMeetingGetSummaryHandler_RepositoryError(t *testing.T) {
	repo := new(MockMeetingRepository)
	repo.
		On("GetSummaryByMeetingAndUser", mock.Anything, uint64(1), uint64(42)).
		Return(nil, errors.New("db is down")).
		Once()

	h := NewMeetingGetSummaryHandler(repo)

	req := withUserID(newGetSummaryRequest(t, "1"), 42)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Contains(t, rec.Body.String(), "Error getting summary")
	repo.AssertExpectations(t)
}

func TestMeetingGetSummaryHandler_Success(t *testing.T) {
	const (
		userID    = uint64(42)
		meetingID = uint64(7)
	)
	createdAt := time.Date(2024, 5, 1, 10, 30, 0, 0, time.UTC)

	dbSymmary := model.MeetingSummaryEntity{
		ID:        1,
		MeetingID: meetingID,
		Summary:   "summary text",
		CreatedAt: pgtype.Timestamptz{Time: createdAt, Valid: true},
	}

	repo := new(MockMeetingRepository)
	repo.
		On("GetSummaryByMeetingAndUser", mock.Anything, meetingID, userID).
		Return(&dbSymmary, nil).
		Once()

	h := NewMeetingGetSummaryHandler(repo)

	req := withUserID(newGetSummaryRequest(t, "7"), userID)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

	var resp model.MeetingGetSummaryResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))

	assert.Equal(t, "summary text", resp.Summary)
	assert.Equal(t, createdAt.Format(time.RFC3339), resp.CreatedAt)

	repo.AssertExpectations(t)
}

func TestMeetingGetSummaryHandler_ErrorStatuses(t *testing.T) {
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
				repo.On("GetSummaryByMeetingAndUser", mock.Anything, uint64(5), uint64(1)).
					Return(nil, repository.ErrNotFound).Once()
			},
			expectedStatus: http.StatusNotFound,
			expectedSubstr: "Summary not found",
		},
		{
			name:     "repo error",
			method:   http.MethodGet,
			withAuth: true,
			pathID:   "5",
			setupMocks: func(repo *MockMeetingRepository) {
				repo.On("GetSummaryByMeetingAndUser", mock.Anything, uint64(5), uint64(1)).
					Return(nil, errors.New("db down")).Once()
			},
			expectedStatus: http.StatusInternalServerError,
			expectedSubstr: "Error getting summary",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := new(MockMeetingRepository)
			if tc.setupMocks != nil {
				tc.setupMocks(repo)
			}
			h := NewMeetingGetSummaryHandler(repo)

			req := httptest.NewRequest(tc.method, "/meetings/"+tc.pathID+"/summary", nil)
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
