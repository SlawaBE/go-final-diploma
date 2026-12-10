package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SlawaBE/go-final-diploma/internal/model"
	"github.com/SlawaBE/go-final-diploma/internal/processor"
	"github.com/SlawaBE/go-final-diploma/internal/repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type MockMeetingStageEnqueuer struct {
	mock.Mock
}

func (m *MockMeetingStageEnqueuer) ProcessFrom(ctx context.Context, meetingID uint64, stage processor.Stage) error {
	args := m.Called(ctx, meetingID, stage)
	return args.Error(0)
}

func newRetryRequest(t *testing.T, id string, query string) *http.Request {
	t.Helper()
	r := withUserID(httptest.NewRequest(http.MethodPost, "/api/meeting/"+id+"/retry"+query, nil), 1)
	r.SetPathValue("id", id)
	return r
}

func TestMeetingRetryHandler_MethodNotAllowed(t *testing.T) {
	repo := new(MockMeetingRepository)
	enqueuer := new(MockMeetingStageEnqueuer)
	h := NewMeetingRetryHandler(repo, enqueuer)

	req := httptest.NewRequest(http.MethodGet, "/api/meeting/1/retry?stage=transcribe", nil)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	repo.AssertNotCalled(t, "GetByIDAndUser", mock.Anything, mock.Anything, mock.Anything)
}

func TestMeetingRetryHandler_Unauthorized(t *testing.T) {
	repo := new(MockMeetingRepository)
	enqueuer := new(MockMeetingStageEnqueuer)
	h := NewMeetingRetryHandler(repo, enqueuer)

	req := httptest.NewRequest(http.MethodPost, "/api/meeting/1/retry?stage=transcribe", nil)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	repo.AssertNotCalled(t, "GetByIDAndUser", mock.Anything, mock.Anything, mock.Anything)
}

func TestMeetingRetryHandler_InvalidID(t *testing.T) {
	repo := new(MockMeetingRepository)
	enqueuer := new(MockMeetingStageEnqueuer)
	h := NewMeetingRetryHandler(repo, enqueuer)

	req := newRetryRequest(t, "abc", "?stage=transcribe")
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	repo.AssertNotCalled(t, "GetByIDAndUser", mock.Anything, mock.Anything, mock.Anything)
}

func TestMeetingRetryHandler_MeetingNotFound(t *testing.T) {
	repo := new(MockMeetingRepository)
	enqueuer := new(MockMeetingStageEnqueuer)
	h := NewMeetingRetryHandler(repo, enqueuer)

	req := newRetryRequest(t, "42", "?stage=transcribe")
	rec := httptest.NewRecorder()

	repo.On("GetByIDAndUser", mock.Anything, uint64(42), uint64(1)).
		Return(nil, repository.ErrNotFound)

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
	enqueuer.AssertNotCalled(t, "ProcessFrom", mock.Anything, mock.Anything, mock.Anything)
}

func TestMeetingRetryHandler_RepositoryError(t *testing.T) {
	repo := new(MockMeetingRepository)
	enqueuer := new(MockMeetingStageEnqueuer)
	h := NewMeetingRetryHandler(repo, enqueuer)

	req := newRetryRequest(t, "42", "?stage=transcribe")
	rec := httptest.NewRecorder()

	repo.On("GetByIDAndUser", mock.Anything, uint64(42), uint64(1)).
		Return(nil, assert.AnError)

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	enqueuer.AssertNotCalled(t, "ProcessFrom", mock.Anything, mock.Anything, mock.Anything)
}

func TestMeetingRetryHandler_Accepted(t *testing.T) {
	tests := []struct {
		name  string
		stage processor.Stage
	}{
		{"transcribe", processor.StageTranscribe},
		{"summarize", processor.StageSummarize},
		{"finalize", processor.StageFinalize},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := new(MockMeetingRepository)
			enqueuer := new(MockMeetingStageEnqueuer)
			h := NewMeetingRetryHandler(repo, enqueuer)

			req := newRetryRequest(t, "42", "?stage="+string(tc.stage))
			rec := httptest.NewRecorder()

			repo.On("GetByIDAndUser", mock.Anything, uint64(42), uint64(1)).
				Return(&model.MeetingEntity{ID: 42, UserID: 1}, nil)
			enqueuer.On("ProcessFrom", mock.Anything, uint64(42), tc.stage).
				Return(nil)

			h.ServeHTTP(rec, req)

			require.Equal(t, http.StatusAccepted, rec.Code)
			enqueuer.AssertExpectations(t)
		})
	}
}

func TestMeetingRetryHandler_EnqueueError(t *testing.T) {
	repo := new(MockMeetingRepository)
	enqueuer := new(MockMeetingStageEnqueuer)
	h := NewMeetingRetryHandler(repo, enqueuer)

	req := newRetryRequest(t, "42", "?stage=transcribe")
	rec := httptest.NewRecorder()

	repo.On("GetByIDAndUser", mock.Anything, uint64(42), uint64(1)).
		Return(&model.MeetingEntity{ID: 42, UserID: 1}, nil)
	enqueuer.On("ProcessFrom", mock.Anything, uint64(42), processor.StageTranscribe).
		Return(assert.AnError)

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	enqueuer.AssertExpectations(t)
}

func TestMeetingRetryHandler_UnknownStage(t *testing.T) {
	repo := new(MockMeetingRepository)
	enqueuer := new(MockMeetingStageEnqueuer)
	h := NewMeetingRetryHandler(repo, enqueuer)

	req := newRetryRequest(t, "42", "?stage=translate")
	rec := httptest.NewRecorder()

	repo.On("GetByIDAndUser", mock.Anything, uint64(42), uint64(1)).
		Return(&model.MeetingEntity{ID: 42, UserID: 1}, nil)

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}
