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

func TestListMeetingsHandler_Success(t *testing.T) {
	createdAt := time.Date(2026, 5, 18, 10, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 5, 18, 11, 0, 0, 0, time.UTC)

	repo := new(MockMeetingRepository)
	repo.On("ListByUser", mock.Anything, uint64(42)).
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

	h := NewListMeetingsHandler(repo)

	ctx := service.WithUserID(context.Background(), 42)
	req := httptest.NewRequest(http.MethodGet, "/meetings", nil).WithContext(ctx)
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
	assert.Nil(t, got[0].ErrorMessage)
	assert.Equal(t, createdAt.Format(time.RFC3339), got[0].CreatedAt)
	assert.Equal(t, updatedAt.Format(time.RFC3339), got[0].UpdatedAt)

	repo.AssertExpectations(t)
}

func TestListMeetingsHandler_MethodNotAllowed(t *testing.T) {
	h := NewListMeetingsHandler(new(MockMeetingRepository))

	req := httptest.NewRequest(http.MethodPost, "/meetings", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
}

func TestListMeetingsHandler_Unauthorized(t *testing.T) {
	h := NewListMeetingsHandler(new(MockMeetingRepository))

	req := httptest.NewRequest(http.MethodGet, "/meetings", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestListMeetingsHandler_NoContent(t *testing.T) {
	repo := new(MockMeetingRepository)
	repo.On("ListByUser", mock.Anything, uint64(42)).
		Return([]model.MeetingEntity{}, nil).
		Once()

	h := NewListMeetingsHandler(repo)

	ctx := service.WithUserID(context.Background(), 42)
	req := httptest.NewRequest(http.MethodGet, "/meetings", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Empty(t, rec.Body.Bytes())
	repo.AssertExpectations(t)
}

func TestListMeetingsHandler_RepoError(t *testing.T) {
	repo := new(MockMeetingRepository)
	repo.On("ListByUser", mock.Anything, uint64(42)).
		Return(nil, errors.New("db error")).
		Once()

	h := NewListMeetingsHandler(repo)

	ctx := service.WithUserID(context.Background(), 42)
	req := httptest.NewRequest(http.MethodGet, "/meetings", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	repo.AssertExpectations(t)
}

func TestListMeetingsHandler_NilSliceIs204(t *testing.T) {
	repo := new(MockMeetingRepository)
	repo.On("ListByUser", mock.Anything, uint64(42)).
		Return(nil, nil).
		Once()

	h := NewListMeetingsHandler(repo)

	ctx := service.WithUserID(context.Background(), uint64(42))
	req := httptest.NewRequest(http.MethodGet, "/meetings", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNoContent, rec.Code)
	repo.AssertExpectations(t)
}
