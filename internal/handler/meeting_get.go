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

type MeetingGetHandler struct {
	repository MeetingRepository
}

func NewMeetingGetHandler(repository MeetingRepository) *MeetingGetHandler {
	return &MeetingGetHandler{
		repository: repository,
	}
}

func (h *MeetingGetHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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

	dbMeeting, err := h.repository.GetByIDAndUser(r.Context(), id, userID)
	if errors.Is(err, repository.ErrNotFound) {
		http.Error(w, "Meeting not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Error getting meeting", http.StatusInternalServerError)
		return
	}

	meeting := model.MeetingGetResponse{
		ID:             dbMeeting.ID,
		Title:          dbMeeting.Title,
		Description:    dbMeeting.Description,
		AudioKey:       dbMeeting.AudioKey,
		AudioSizeBytes: dbMeeting.AudioSizeBytes,
		AudioDurationS: dbMeeting.AudioDurationS,
		Status:         dbMeeting.Status,
		ErrorMessage:   dbMeeting.ErrorMessage,
		CreatedAt:      dbMeeting.CreatedAt.Time.Format(time.RFC3339),
		UpdatedAt:      dbMeeting.UpdatedAt.Time.Format(time.RFC3339),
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
