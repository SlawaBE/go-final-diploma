package processor

import (
	"context"

	"github.com/SlawaBE/go-final-diploma/internal/model"
)

type MeetingRepository interface {
	UpdateStatus(ctx context.Context, id uint64, status model.MeetingStatus, errorMessage *string) error
	SaveTranscript(ctx context.Context, meetingID uint64, text string) error
	SaveSummary(ctx context.Context, meetingID uint64, text string) error
	GetTranscriptByMeeting(ctx context.Context, meetingID uint64) (*model.MeetingTranscriptEntity, error)
	GetSummaryByMeeting(ctx context.Context, meetingID uint64) (*model.MeetingSummaryEntity, error)
	ListActiveMeetings(ctx context.Context) ([]model.ActiveMeeting, error)
}

type Transcriber interface {
	Transcribe(ctx context.Context, meetingID uint64) (string, error)
}

type Summarizer interface {
	Summarize(ctx context.Context, meetingID uint64) (string, error)
}
