package handler

import (
	"context"
	"io"

	"github.com/SlawaBE/go-final-diploma/internal/model"
	"github.com/SlawaBE/go-final-diploma/internal/processor"
)

type TokenService interface {
	BuildJWTString(userID uint64) (string, error)
}

type UserRepository interface {
	SaveUser(ctx context.Context, user *model.User) error
	GetUserByLogin(ctx context.Context, login string) (*model.User, error)
}

type MeetingRepository interface {
	Create(ctx context.Context, p model.CreateMeetingRequest) (uint64, error)
	GetByIDAndUser(ctx context.Context, id, userID uint64) (*model.MeetingEntity, error)
	ListByUser(ctx context.Context, userID uint64) ([]model.MeetingEntity, error)
	GetTranscriptByMeetingAndUser(ctx context.Context, meetingID, userID uint64) (*model.MeetingTranscriptEntity, error)
	GetSummaryByMeetingAndUser(ctx context.Context, meetingID, userID uint64) (*model.MeetingSummaryEntity, error)
	SearchBySummary(ctx context.Context, userID uint64, query string) ([]model.MeetingEntity, error)
}

type StorageService interface {
	Save(r io.Reader) (string, error)
	Load(key string) (io.ReadCloser, error)
}

type MeetingEnqueuer interface {
	Enqueue(ctx context.Context, meetingID uint64) error
}

type MeetingStageEnqueuer interface {
	ProcessFrom(ctx context.Context, meetingID uint64, stage processor.Stage) error
}
