package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/SlawaBE/go-final-diploma/internal/model"
	"github.com/SlawaBE/go-final-diploma/internal/service"
)

func TestMeetingSearchHandler_Success(t *testing.T) {
	createdAt := time.Date(2026, 5, 18, 10, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 5, 18, 11, 0, 0, 0, time.UTC)

	repo := new(MockMeetingRepository)
	repo.On("SearchBySummary", mock.Anything, uint64(42), "проект").
		Return([]model.MeetingEntity{
			{
				ID:           1,
				UserID:       42,
				Title:        "Test meeting",
				Description:  Ptr("desc"),
				Status:       model.MeetingStatusCompleted,
				ErrorMessage: nil,
				CreatedAt:    pgtype.Timestamptz{Time: createdAt, Valid: true},
				UpdatedAt:    pgtype.Timestamptz{Time: updatedAt, Valid: true},
			},
		}, nil).
		Once()

	h := NewMeetingSearchHandler(repo)

	ctx := service.WithUserID(context.Background(), 42)
	req := httptest.NewRequest(http.MethodGet, "/api/search?query=проект", nil).WithContext(ctx)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

	var got []model.MeetingItem
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	require.Len(t, got, 1)

	assert.Equal(t, uint64(1), got[0].ID)
	assert.Equal(t, "Test meeting", got[0].Title)
	assert.Equal(t, "desc", *got[0].Description)
	assert.Equal(t, createdAt.Format(time.RFC3339), got[0].CreatedAt)
	assert.Equal(t, updatedAt.Format(time.RFC3339), got[0].UpdatedAt)

	repo.AssertExpectations(t)
}

func TestMeetingSearchHandler_MissingQuery(t *testing.T) {
	repo := new(MockMeetingRepository)
	h := NewMeetingSearchHandler(repo)

	ctx := service.WithUserID(context.Background(), 42)
	req := httptest.NewRequest(http.MethodGet, "/api/search", nil).WithContext(ctx)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	repo.AssertNotCalled(t, "SearchBySummary", mock.Anything, mock.Anything, mock.Anything)
}

func TestMeetingSearchHandler_EmptyQueryIs400(t *testing.T) {
	repo := new(MockMeetingRepository)
	h := NewMeetingSearchHandler(repo)

	ctx := service.WithUserID(context.Background(), 42)
	req := httptest.NewRequest(http.MethodGet, "/api/search?query=%20%20", nil).WithContext(ctx)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	repo.AssertNotCalled(t, "SearchBySummary", mock.Anything, mock.Anything, mock.Anything)
}

func TestMeetingSearchHandler_MethodNotAllowed(t *testing.T) {
	h := NewMeetingSearchHandler(new(MockMeetingRepository))

	req := httptest.NewRequest(http.MethodPost, "/api/search?query=x", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
}

func TestMeetingSearchHandler_Unauthorized(t *testing.T) {
	h := NewMeetingSearchHandler(new(MockMeetingRepository))

	req := httptest.NewRequest(http.MethodGet, "/api/search?query=x", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestMeetingSearchHandler_NoMatchesIs204(t *testing.T) {
	repo := new(MockMeetingRepository)
	repo.On("SearchBySummary", mock.Anything, uint64(42), "нет Such a query").
		Return([]model.MeetingEntity{}, nil).
		Once()

	h := NewMeetingSearchHandler(repo)

	ctx := service.WithUserID(context.Background(), 42)
	req := httptest.NewRequest(http.MethodGet, "/api/search?query=нет+Such+a+query", nil).WithContext(ctx)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Empty(t, rec.Body.Bytes())
	repo.AssertExpectations(t)
}

func TestMeetingSearchHandler_RepoError(t *testing.T) {
	repo := new(MockMeetingRepository)
	repo.On("SearchBySummary", mock.Anything, uint64(42), "проект").
		Return(nil, errors.New("db error")).
		Once()

	h := NewMeetingSearchHandler(repo)

	ctx := service.WithUserID(context.Background(), 42)
	req := httptest.NewRequest(http.MethodGet, "/api/search?query=проект", nil).WithContext(ctx)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	repo.AssertExpectations(t)
}

func TestMeetingSearchHandler_QueryIsTrimmed(t *testing.T) {
	repo := new(MockMeetingRepository)
	repo.On("SearchBySummary", mock.Anything, uint64(42), "проект").
		Return([]model.MeetingEntity{}, nil).
		Once()

	h := NewMeetingSearchHandler(repo)

	ctx := service.WithUserID(context.Background(), 42)
	req := httptest.NewRequest(http.MethodGet, "/api/search?query=+%D0%BF%D1%80%D0%BE%D0%B5%D0%BA%D1%82+", nil).WithContext(ctx)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNoContent, rec.Code)
	repo.AssertExpectations(t)
}
