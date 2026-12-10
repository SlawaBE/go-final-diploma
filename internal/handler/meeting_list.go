package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/SlawaBE/go-final-diploma/internal/model"
	"github.com/SlawaBE/go-final-diploma/internal/service"
)

type ListMeetingsHandler struct {
	repository MeetingRepository
}

func NewListMeetingsHandler(repository MeetingRepository) *ListMeetingsHandler {
	return &ListMeetingsHandler{
		repository: repository,
	}
}

func (h *ListMeetingsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	userID, ok := service.GetUserIDFromContext(r.Context())
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	dbMeetings, err := h.repository.ListByUser(r.Context(), userID)
	if err != nil {
		http.Error(w, "Error searching meetings", http.StatusInternalServerError)
		return
	}

	if len(dbMeetings) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	meetings := make([]model.MeetingItem, len(dbMeetings))

	for i, v := range dbMeetings {
		meetings[i] = model.MeetingItem{
			ID:           v.ID,
			Title:        v.Title,
			Description:  v.Description,
			Status:       v.Status,
			ErrorMessage: v.ErrorMessage,
			CreatedAt:    v.CreatedAt.Time.Format(time.RFC3339),
			UpdatedAt:    v.UpdatedAt.Time.Format(time.RFC3339),
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json, err := json.Marshal(meetings)
	if err != nil {
		http.Error(w, "Error marshalling response", http.StatusInternalServerError)
		return
	}
	w.Write(json)
}
