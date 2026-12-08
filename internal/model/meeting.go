package model

import "github.com/jackc/pgx/v5/pgtype"

type MeetingStatus string

const (
	MeetingStatusCreated     MeetingStatus = "created"
	MeetingStatusProcessing  MeetingStatus = "processing"
	MeetingStatusTranscribed MeetingStatus = "transcribed"
	MeetingStatusSummarized  MeetingStatus = "summarized"
	MeetingStatusCompleted   MeetingStatus = "completed"
	MeetingStatusFailed      MeetingStatus = "failed"
)

func (s MeetingStatus) IsActive() bool {
	switch s {
	case MeetingStatusCreated,
		MeetingStatusProcessing,
		MeetingStatusTranscribed,
		MeetingStatusSummarized:
		return true
	default:
		return false
	}
}

func (s MeetingStatus) IsTerminal() bool {
	return s == MeetingStatusCompleted || s == MeetingStatusFailed
}

type MeetingEntity struct {
	ID          uint64
	UserID      uint64
	Title       string
	Description *string

	AudioKey       string
	AudioSizeBytes *int64
	AudioDurationS *int32

	Status       MeetingStatus
	ErrorMessage *string

	CreatedAt pgtype.Timestamptz
	UpdatedAt pgtype.Timestamptz
}

type ActiveMeeting struct {
	ID            uint64
	Status        MeetingStatus
	HasTranscript bool
	HasSummary    bool
}

type MeetingTranscriptEntity struct {
	ID        uint64
	MeetingID uint64
	FullText  string
	CreatedAt pgtype.Timestamptz
}

type MeetingSummaryEntity struct {
	ID        uint64
	MeetingID uint64
	Summary   string
	CreatedAt pgtype.Timestamptz
}

type CreateMeetingRequest struct {
	UserID         uint64
	Title          string
	Description    *string
	AudioKey       string
	AudioSizeBytes *int64
}

type MeetingItem struct {
	ID           uint64        `json:"id"`
	Title        string        `json:"title"`
	Description  *string       `json:"description,omitempty"`
	Status       MeetingStatus `json:"status"`
	ErrorMessage *string       `json:"error_message,omitempty"`
	CreatedAt    string        `json:"created_at"`
	UpdatedAt    string        `json:"updated_at"`
}

type MeetingCreateResponse struct {
	ID uint64 `json:"id"`
}

type MeetingGetResponse struct {
	ID             uint64        `json:"id"`
	Title          string        `json:"title"`
	Description    *string       `json:"description,omitempty"`
	AudioKey       string        `json:"audio_key"`
	AudioSizeBytes *int64        `json:"audio_size_bytes,omitempty"`
	AudioDurationS *int32        `json:"audio_duration_s,omitempty"`
	Status         MeetingStatus `json:"status"`
	ErrorMessage   *string       `json:"error_message,omitempty"`
	CreatedAt      string        `json:"created_at"`
	UpdatedAt      string        `json:"updated_at"`
}

type MeetingGetTranscriptResponse struct {
	FullText  string `json:"full_text"`
	CreatedAt string `json:"created_at"`
}

type MeetingGetSummaryResponse struct {
	Summary   string `json:"summary"`
	CreatedAt string `json:"created_at"`
}
