package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SlawaBE/go-final-diploma/internal/model"
	"github.com/SlawaBE/go-final-diploma/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type MockMeetingRepository struct {
	mock.Mock
}

func (m *MockMeetingRepository) Create(ctx context.Context, req model.CreateMeetingRequest) (uint64, error) {
	args := m.Called(ctx, req)
	return args.Get(0).(uint64), args.Error(1)
}

func (m *MockMeetingRepository) GetByIDAndUser(ctx context.Context, id, userID uint64) (*model.MeetingEntity, error) {
	args := m.Called(ctx, id, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.MeetingEntity), args.Error(1)
}

func (m *MockMeetingRepository) ListByUser(ctx context.Context, userID uint64) ([]model.MeetingEntity, error) {
	args := m.Called(ctx, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]model.MeetingEntity), args.Error(1)
}

func (m *MockMeetingRepository) GetTranscriptByMeetingAndUser(ctx context.Context, meetingID, userID uint64) (*model.MeetingTranscriptEntity, error) {
	args := m.Called(ctx, meetingID, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.MeetingTranscriptEntity), args.Error(1)
}

func (m *MockMeetingRepository) GetSummaryByMeetingAndUser(ctx context.Context, meetingID, userID uint64) (*model.MeetingSummaryEntity, error) {
	args := m.Called(ctx, meetingID, userID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.MeetingSummaryEntity), args.Error(1)
}

func (m *MockMeetingRepository) SearchBySummary(ctx context.Context, userID uint64, query string) ([]model.MeetingEntity, error) {
	args := m.Called(ctx, userID, query)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]model.MeetingEntity), args.Error(1)
}

type MockStorageService struct {
	mock.Mock
}

func (m *MockStorageService) Save(r io.Reader) (string, error) {
	args := m.Called(r)
	return args.String(0), args.Error(1)
}

func (m *MockStorageService) Load(key string) (io.ReadCloser, error) {
	args := m.Called(key)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(io.ReadCloser), args.Error(1)
}

type MockMeetingEnqueuer struct {
	mock.Mock
}

func (m *MockMeetingEnqueuer) Enqueue(ctx context.Context, meetingID uint64) error {
	args := m.Called(ctx, meetingID)
	return args.Error(0)
}

func buildMultipartBody(t *testing.T, fields map[string]string, fileName string, fileContent []byte) (*bytes.Buffer, string) {
	t.Helper()

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	for k, v := range fields {
		require.NoError(t, writer.WriteField(k, v))
	}

	if fileName != "" {
		part, err := writer.CreateFormFile("file", fileName)
		require.NoError(t, err)
		_, err = part.Write(fileContent)
		require.NoError(t, err)
	}

	require.NoError(t, writer.Close())
	return body, writer.FormDataContentType()
}

func withUserID(r *http.Request, userID uint64) *http.Request {
	ctx := service.WithUserID(r.Context(), userID)
	return r.WithContext(ctx)
}

func TestCreateMeetingHandler_MethodNotAllowed(t *testing.T) {
	repo := new(MockMeetingRepository)
	storage := new(MockStorageService)
	enqueuer := new(MockMeetingEnqueuer)
	h := NewCreateMeetingHandler(repo, storage, enqueuer, 0)

	req := httptest.NewRequest(http.MethodGet, "/meetings", nil)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	assert.Contains(t, rec.Body.String(), "method not allowed")

	// Моки не должны были вызываться
	repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
	storage.AssertNotCalled(t, "Save", mock.Anything)
}

func TestCreateMeetingHandler_Unauthorized(t *testing.T) {
	repo := new(MockMeetingRepository)
	storage := new(MockStorageService)
	enqueuer := new(MockMeetingEnqueuer)
	h := NewCreateMeetingHandler(repo, storage, enqueuer, 0)

	req := httptest.NewRequest(http.MethodPost, "/meetings", nil)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
	storage.AssertNotCalled(t, "Save", mock.Anything)
}

func TestCreateMeetingHandler_ParseMultipartError(t *testing.T) {
	repo := new(MockMeetingRepository)
	storage := new(MockStorageService)
	enqueuer := new(MockMeetingEnqueuer)
	h := NewCreateMeetingHandler(repo, storage, enqueuer, 0)

	req := httptest.NewRequest(http.MethodPost, "/meetings", strings.NewReader("not multipart"))
	req.Header.Set("Content-Type", "application/json")
	req = withUserID(req, 1)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	storage.AssertNotCalled(t, "Save", mock.Anything)
	repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestCreateMeetingHandler_NoFile(t *testing.T) {
	repo := new(MockMeetingRepository)
	storage := new(MockStorageService)
	enqueuer := new(MockMeetingEnqueuer)
	h := NewCreateMeetingHandler(repo, storage, enqueuer, 0)

	body, contentType := buildMultipartBody(t, map[string]string{
		"title":       "Test",
		"description": "Desc",
	}, "", nil)

	req := httptest.NewRequest(http.MethodPost, "/meetings", body)
	req.Header.Set("Content-Type", contentType)
	req = withUserID(req, 1)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "failed to get file")
	storage.AssertNotCalled(t, "Save", mock.Anything)
}

func TestCreateMeetingHandler_TooLarge(t *testing.T) {
	repo := new(MockMeetingRepository)
	storage := new(MockStorageService)
	enqueuer := new(MockMeetingEnqueuer)
	h := NewCreateMeetingHandler(repo, storage, enqueuer, 128)

	body, contentType := buildMultipartBody(t, map[string]string{
		"title": "Test",
	}, "audio.mp3", bytes.Repeat([]byte("x"), 4096))

	req := httptest.NewRequest(http.MethodPost, "/meetings", body)
	req.Header.Set("Content-Type", contentType)
	req = withUserID(req, 1)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	assert.Contains(t, rec.Body.String(), "upload exceeds size limit")
	storage.AssertNotCalled(t, "Save", mock.Anything)
	repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestCreateMeetingHandler_StorageError(t *testing.T) {
	repo := new(MockMeetingRepository)
	storage := new(MockStorageService)

	enqueuer := new(MockMeetingEnqueuer)

	storage.
		On("Save", mock.Anything).
		Return("", errors.New("disk full")).
		Once()

	h := NewCreateMeetingHandler(repo, storage, enqueuer, 0)

	body, contentType := buildMultipartBody(t, map[string]string{
		"title": "Test",
	}, "audio.mp3", []byte("audio data"))

	req := httptest.NewRequest(http.MethodPost, "/meetings", body)
	req.Header.Set("Content-Type", contentType)
	req = withUserID(req, 1)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Contains(t, rec.Body.String(), "error save file to storage")

	storage.AssertExpectations(t)
	repo.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

func TestCreateMeetingHandler_RepositoryError(t *testing.T) {
	repo := new(MockMeetingRepository)
	storage := new(MockStorageService)

	enqueuer := new(MockMeetingEnqueuer)

	storage.
		On("Save", mock.Anything).
		Return("saved-key", nil).
		Once()

	repo.
		On("Create", mock.Anything, mock.AnythingOfType("model.CreateMeetingRequest")).
		Return(uint64(0), errors.New("db error")).
		Once()

	h := NewCreateMeetingHandler(repo, storage, enqueuer, 0)

	body, contentType := buildMultipartBody(t, map[string]string{
		"title": "Test",
	}, "audio.mp3", []byte("audio data"))

	req := httptest.NewRequest(http.MethodPost, "/meetings", body)
	req.Header.Set("Content-Type", contentType)
	req = withUserID(req, 1)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Contains(t, rec.Body.String(), "error create meeting")

	repo.AssertExpectations(t)
	storage.AssertExpectations(t)
}

func TestCreateMeetingHandler_Success(t *testing.T) {
	const (
		userID      = uint64(42)
		meetingID   = uint64(100)
		expectedKey = "saved-key-123"
		title       = "My Meeting"
		description = "Some description"
	)
	fileContent := []byte("audio content bytes")

	repo := new(MockMeetingRepository)
	storage := new(MockStorageService)
	enqueuer := new(MockMeetingEnqueuer)

	// Проверяем содержимое файла, дошедшего до storage
	storage.
		On("Save", mock.MatchedBy(func(r io.Reader) bool {
			data, err := io.ReadAll(r)
			return err == nil && bytes.Equal(data, fileContent)
		})).
		Return(expectedKey, nil).
		Once()

	// Проверяем все поля, переданные в репозиторий
	repo.
		On("Create", mock.Anything, mock.MatchedBy(func(req model.CreateMeetingRequest) bool {
			return req.UserID == userID &&
				req.Title == title &&
				req.Description != nil && *req.Description == description &&
				req.AudioKey == expectedKey &&
				req.AudioSizeBytes != nil && *req.AudioSizeBytes == int64(len(fileContent))
		})).
		Return(meetingID, nil).
		Once()

	// Задача обработки ставится после успешного создания встречи
	enqueuer.
		On("Enqueue", mock.Anything, meetingID).
		Return(nil).
		Once()

	h := NewCreateMeetingHandler(repo, storage, enqueuer, 0)

	body, contentType := buildMultipartBody(t, map[string]string{
		"title":       title,
		"description": description,
	}, "audio.mp3", fileContent)

	req := httptest.NewRequest(http.MethodPost, "/meetings", body)
	req.Header.Set("Content-Type", contentType)
	req = withUserID(req, userID)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

	var resp model.MeetingCreateResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, meetingID, resp.ID)

	repo.AssertExpectations(t)
	storage.AssertExpectations(t)
	enqueuer.AssertExpectations(t)
}

func TestCreateMeetingHandler_EnqueueErrorDoesNotFailResponse(t *testing.T) {
	repo := new(MockMeetingRepository)
	storage := new(MockStorageService)
	enqueuer := new(MockMeetingEnqueuer)

	storage.
		On("Save", mock.Anything).
		Return("saved-key", nil).
		Once()

	repo.
		On("Create", mock.Anything, mock.Anything).
		Return(uint64(7), nil).
		Once()

	enqueuer.
		On("Enqueue", mock.Anything, uint64(7)).
		Return(errors.New("queue full")).
		Once()

	h := NewCreateMeetingHandler(repo, storage, enqueuer, 0)

	body, contentType := buildMultipartBody(t, map[string]string{"title": "Test"}, "audio.mp3", []byte("audio data"))

	req := httptest.NewRequest(http.MethodPost, "/meetings", body)
	req.Header.Set("Content-Type", contentType)
	req = withUserID(req, 1)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

	var resp model.MeetingCreateResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, uint64(7), resp.ID)

	repo.AssertExpectations(t)
	storage.AssertExpectations(t)
	enqueuer.AssertExpectations(t)
}

// Табличный тест на статусы — удобно расширять
func TestCreateMeetingHandler_ErrorStatuses(t *testing.T) {
	tests := []struct {
		name           string
		method         string
		withAuth       bool
		buildBody      func(t *testing.T) (*bytes.Buffer, string)
		setupMocks     func(repo *MockMeetingRepository, storage *MockStorageService)
		expectedStatus int
		expectedSubstr string
	}{
		{
			name:           "method not allowed",
			method:         http.MethodPut,
			withAuth:       true,
			expectedStatus: http.StatusMethodNotAllowed,
			expectedSubstr: "method not allowed",
		},
		{
			name:           "unauthorized",
			method:         http.MethodPost,
			withAuth:       false,
			expectedStatus: http.StatusUnauthorized,
			expectedSubstr: "Unauthorized",
		},
		{
			name:     "storage error",
			method:   http.MethodPost,
			withAuth: true,
			buildBody: func(t *testing.T) (*bytes.Buffer, string) {
				return buildMultipartBody(t, map[string]string{"title": "t"}, "a.mp3", []byte("x"))
			},
			setupMocks: func(repo *MockMeetingRepository, storage *MockStorageService) {
				storage.On("Save", mock.Anything).Return("", errors.New("boom")).Once()
			},
			expectedStatus: http.StatusInternalServerError,
			expectedSubstr: "error save file to storage",
		},
		{
			name:     "repo error",
			method:   http.MethodPost,
			withAuth: true,
			buildBody: func(t *testing.T) (*bytes.Buffer, string) {
				return buildMultipartBody(t, map[string]string{"title": "t"}, "a.mp3", []byte("x"))
			},
			setupMocks: func(repo *MockMeetingRepository, storage *MockStorageService) {
				storage.On("Save", mock.Anything).Return("key", nil).Once()
				repo.On("Create", mock.Anything, mock.Anything).Return(uint64(0), errors.New("db down")).Once()
			},
			expectedStatus: http.StatusInternalServerError,
			expectedSubstr: "error create meeting",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := new(MockMeetingRepository)
			storage := new(MockStorageService)
			enqueuer := new(MockMeetingEnqueuer)
			if tc.setupMocks != nil {
				tc.setupMocks(repo, storage)
			}

			h := NewCreateMeetingHandler(repo, storage, enqueuer, 0)

			var req *http.Request
			if tc.buildBody != nil {
				body, ct := tc.buildBody(t)
				req = httptest.NewRequest(tc.method, "/meetings", body)
				req.Header.Set("Content-Type", ct)
			} else {
				req = httptest.NewRequest(tc.method, "/meetings", nil)
			}

			if tc.withAuth {
				req = withUserID(req, 1)
			}

			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			assert.Equal(t, tc.expectedStatus, rec.Code, "body: %s", rec.Body.String())
			if tc.expectedSubstr != "" {
				assert.Contains(t, rec.Body.String(), tc.expectedSubstr)
			}

			repo.AssertExpectations(t)
			storage.AssertExpectations(t)
		})
	}
}
