package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/SlawaBE/go-final-diploma/internal/model"
	"github.com/SlawaBE/go-final-diploma/internal/repository"
	"github.com/SlawaBE/go-final-diploma/internal/service"
)

type MeetingGetTranscriptHandler struct {
	repository MeetingRepository
}

func NewMeetingGetTranscriptHandler(repository MeetingRepository) *MeetingGetTranscriptHandler {
	return &MeetingGetTranscriptHandler{
		repository: repository,
	}
}

func (h *MeetingGetTranscriptHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	userID, ok := service.GetUserIDFromContext(r.Context())
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	meetingId := r.PathValue("id")
	id, err := strconv.ParseUint(meetingId, 10, 64)
	if err != nil {
		http.Error(w, "Error decoding id", http.StatusInternalServerError)
		return
	}

	dbMeeting, err := h.repository.GetTranscriptByMeetingAndUser(r.Context(), id, userID)
	if errors.Is(err, repository.ErrNotFound) {
		http.Error(w, "Transcript not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Error getting transcript", http.StatusInternalServerError)
		return
	}

	meeting := model.MeetingGetTranscriptResponse{
		FullText:  dbMeeting.FullText,
		CreatedAt: dbMeeting.CreatedAt.Time.Format(time.RFC3339),
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json, err := json.Marshal(meeting)
	if err != nil {
		http.Error(w, "Error marshalling response", http.StatusInternalServerError)
		return
	}
	w.Write(json)
}
