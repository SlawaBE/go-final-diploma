package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/SlawaBE/go-final-diploma/internal/logger"
	"github.com/SlawaBE/go-final-diploma/internal/processor"
	"github.com/SlawaBE/go-final-diploma/internal/repository"
	"github.com/SlawaBE/go-final-diploma/internal/service"
)

type MeetingRetryHandler struct {
	repository MeetingRepository
	enqueuer   MeetingStageEnqueuer
}

func NewMeetingRetryHandler(repository MeetingRepository, enqueuer MeetingStageEnqueuer) *MeetingRetryHandler {
	return &MeetingRetryHandler{
		repository: repository,
		enqueuer:   enqueuer,
	}
}

func (h *MeetingRetryHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	userID, ok := service.GetUserIDFromContext(r.Context())
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	meetingID, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "Error decoding id", http.StatusInternalServerError)
		return
	}

	if _, err = h.repository.GetByIDAndUser(r.Context(), meetingID, userID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			http.Error(w, "Meeting not found", http.StatusNotFound)
			return
		}
		http.Error(w, "Error getting meeting", http.StatusInternalServerError)
		return
	}

	stage := processor.Stage(r.URL.Query().Get("stage"))
	switch stage {
	case processor.StageTranscribe, processor.StageSummarize, processor.StageFinalize:
	default:
		http.Error(w, "Unknown stage", http.StatusBadRequest)
		return
	}

	if err = h.enqueuer.ProcessFrom(r.Context(), meetingID, stage); err != nil {
		logger.Log.Error(
			"error enqueue meeting retry",
			slog.Uint64("meetingID", meetingID),
			"stage", stage,
			logger.Err(err),
		)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusAccepted)
}
