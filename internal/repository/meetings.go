package repository

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"github.com/SlawaBE/go-final-diploma/internal/logger"
	"github.com/SlawaBE/go-final-diploma/internal/model"
)

type MeetingRepository struct {
	db *sql.DB
}

func NewMeetingRepository(db *sql.DB) *MeetingRepository {
	return &MeetingRepository{
		db: db,
	}
}

const (
	selectMeetingByUser = `
		SELECT id, user_id, title, description, audio_key, audio_size_bytes, audio_duration_s, status, error_message, created_at, updated_at
		FROM meetings
		WHERE user_id = $1
		ORDER BY created_at DESC
	`
	insertMeeting = `
		INSERT INTO meetings (
			user_id, title, description, audio_key, audio_size_bytes, status
		)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id
	`
	selectMeetingByIDAndUser = `
		SELECT id, user_id, title, description, audio_key, audio_size_bytes, audio_duration_s, status, error_message, created_at, updated_at
		FROM meetings
		WHERE id = $1 AND user_id = $2
	`
	selectTranscriptByMeetingAndUser = `
		SELECT t.id, t.meeting_id, t.full_text, t.created_at
		FROM meeting_transcripts t
		JOIN meetings m ON m.id = t.meeting_id
		WHERE t.meeting_id = $1 AND m.user_id = $2
	`
)

func (r *MeetingRepository) ListByUser(ctx context.Context, userID uint64) ([]model.MeetingEntity, error) {
	meetings := make([]model.MeetingEntity, 0)
	rows, err := r.db.QueryContext(ctx, selectMeetingByUser, userID)
	if err != nil {
		logger.Log.Error("error query", logger.Err(err))
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var meeting model.MeetingEntity
		if err = rows.Scan(&meeting.ID, &meeting.UserID, &meeting.Title, &meeting.Description, &meeting.AudioKey, &meeting.AudioSizeBytes, &meeting.AudioDurationS, &meeting.Status, &meeting.ErrorMessage, &meeting.CreatedAt, &meeting.UpdatedAt); err != nil {
			logger.Log.Error("error get order", slog.Uint64("userId", userID), logger.Err(err))
			return nil, err
		}
		meetings = append(meetings, meeting)
	}

	err = rows.Err()
	if err != nil {
		logger.Log.Error("error get meetings", logger.Err(err))
		return nil, err
	}
	return meetings, nil
}

func (r *MeetingRepository) Create(ctx context.Context, p model.CreateMeetingRequest) (uint64, error) {
	var id uint64
	err := r.db.QueryRowContext(
		ctx,
		insertMeeting,
		p.UserID,
		p.Title,
		p.Description,
		p.AudioKey,
		p.AudioSizeBytes,
		model.MeetingStatusCreated,
	).Scan(&id)
	if err != nil {
		logger.Log.Error(
			"error save meeting",
			slog.Uint64("userID", p.UserID),
			logger.Err(err),
		)
		return 0, err
	}

	return id, nil
}

func (r *MeetingRepository) GetByIDAndUser(ctx context.Context, id, userID uint64) (*model.MeetingEntity, error) {
	var meeting model.MeetingEntity
	err := r.db.QueryRowContext(ctx, selectMeetingByIDAndUser, id, userID).Scan(
		&meeting.ID,
		&meeting.UserID,
		&meeting.Title,
		&meeting.Description,
		&meeting.AudioKey,
		&meeting.AudioSizeBytes,
		&meeting.AudioDurationS,
		&meeting.Status,
		&meeting.ErrorMessage,
		&meeting.CreatedAt,
		&meeting.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		logger.Log.Error(
			"error get meeting by id and user",
			slog.Uint64("id", id),
			slog.Uint64("userID", userID),
			logger.Err(err),
		)
		return nil, err
	}

	return &meeting, nil
}

func (r *MeetingRepository) GetTranscriptByMeetingAndUser(ctx context.Context, meetingID, userID uint64) (*model.MeetingTranscriptEntity, error) {
	var transcript model.MeetingTranscriptEntity
	err := r.db.QueryRowContext(ctx, selectTranscriptByMeetingAndUser, meetingID, userID).Scan(
		&transcript.ID,
		&transcript.MeetingID,
		&transcript.FullText,
		&transcript.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		logger.Log.Error(
			"error get transcript by meeting and user",
			slog.Uint64("meetingID", meetingID),
			slog.Uint64("userID", userID),
			logger.Err(err),
		)
		return nil, err
	}

	return &transcript, nil
}

func (r *MeetingRepository) GetSummaryByMeetingAndUser(ctx context.Context, meetingID, userID uint64) (*model.MeetingSummaryEntity, error) {
	var summary model.MeetingSummaryEntity
	err := r.db.QueryRowContext(ctx, selectTranscriptByMeetingAndUser, meetingID, userID).Scan(
		&summary.ID,
		&summary.MeetingID,
		&summary.Summary,
		&summary.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		logger.Log.Error(
			"error get summary by meeting and user",
			slog.Uint64("meetingID", meetingID),
			slog.Uint64("userID", userID),
			logger.Err(err),
		)
		return nil, err
	}

	return &summary, nil
}
