package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/SlawaBE/go-final-diploma/internal/logger"
	"github.com/SlawaBE/go-final-diploma/internal/model"
	"github.com/SlawaBE/go-final-diploma/internal/service"
)

type CreateMeetingHandler struct {
	repository     MeetingRepository
	storage        StorageService
	enqueuer       MeetingEnqueuer
	maxUploadBytes int64
}

func NewCreateMeetingHandler(repository MeetingRepository, storage StorageService, enqueuer MeetingEnqueuer, maxUploadBytes int64) *CreateMeetingHandler {
	return &CreateMeetingHandler{
		repository:     repository,
		storage:        storage,
		enqueuer:       enqueuer,
		maxUploadBytes: maxUploadBytes,
	}
}

func (h *CreateMeetingHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	userID, ok := service.GetUserIDFromContext(r.Context())
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	if h.maxUploadBytes > 0 {
		r.Body = http.MaxBytesReader(w, r.Body, h.maxUploadBytes)
	}

	if err := r.ParseMultipartForm(16 << 20); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			http.Error(w, "upload exceeds size limit", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "failed to parse multipart form: "+err.Error(), http.StatusBadRequest)
		return
	}

	title := r.FormValue("title")
	description := r.FormValue("description")

	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "failed to get file: "+err.Error(), http.StatusBadRequest)
		return
	}
	defer file.Close()

	key, err := h.storage.Save(file)
	if err != nil {
		http.Error(w, "error save file to storage: "+err.Error(), http.StatusInternalServerError)
		return
	}
	size := header.Size

	meetingID, err := h.repository.Create(r.Context(), model.CreateMeetingRequest{
		UserID:         userID,
		Title:          title,
		Description:    &description,
		AudioKey:       key,
		AudioSizeBytes: &size,
	})
	if err != nil {
		http.Error(w, "error create meeting: "+err.Error(), http.StatusInternalServerError)
		return
	}

	if err = h.enqueuer.Enqueue(r.Context(), meetingID); err != nil {
		logger.Log.Error(
			"error enqueue meeting processing",
			slog.Uint64("meetingID", meetingID),
			logger.Err(err),
		)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json, err := json.Marshal(model.MeetingCreateResponse{ID: meetingID})
	if err != nil {
		http.Error(w, "error marshalling response", http.StatusInternalServerError)
		return
	}
	w.Write(json)
}
