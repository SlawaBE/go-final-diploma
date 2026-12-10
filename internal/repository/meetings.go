package repository

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"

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
	selectAudioKeyByID = `
		SELECT audio_key
		FROM meetings
		WHERE id = $1
	`
	selectMeetingMetaByID = `
		SELECT title, description
		FROM meetings
		WHERE id = $1
	`
	selectTranscriptByMeetingAndUser = `
		SELECT t.id, t.meeting_id, t.full_text, t.created_at
		FROM meeting_transcripts t
		JOIN meetings m ON m.id = t.meeting_id
		WHERE t.meeting_id = $1 AND m.user_id = $2
	`
	selectTranscriptByMeeting = `
		SELECT id, meeting_id, full_text, created_at
		FROM meeting_transcripts
		WHERE meeting_id = $1
	`
	selectSummaryByMeeting = `
		SELECT id, meeting_id, summary, created_at
		FROM meeting_summaries
		WHERE meeting_id = $1
	`
	selectSummaryByMeetingAndUser = `
		SELECT s.id, s.meeting_id, s.summary, s.created_at
		FROM meeting_summaries s
		JOIN meetings m ON m.id = s.meeting_id
		WHERE s.meeting_id = $1 AND m.user_id = $2
	`
	// % и _ в шаблоне экранируются на стороне вызывающего кода; \ служит escape-символом.
	// ESCAPE записан через E'\\' (в обычном литерале \' съедает backslash по правилу C-строки).
	selectMeetingsBySummarySubstring = `
		SELECT m.id, m.user_id, m.title, m.description, m.audio_key, m.audio_size_bytes, m.audio_duration_s, m.status, m.error_message, m.created_at, m.updated_at
		FROM meetings m
		JOIN meeting_summaries s ON s.meeting_id = m.id
		WHERE m.user_id = $1 AND s.summary ILIKE '%' || $2 || '%' ESCAPE E'\\'
		ORDER BY m.created_at DESC
	`
	updateMeetingStatus = `
		UPDATE meetings
		SET status = $2, error_message = $3, updated_at = now()
		WHERE id = $1
	`
	// Соотношение 1:1 с встречей (uq_transcripts_meeting / uq_summaries_meeting):
	// при повторной обработке текст перезаписывается, id сохраняется.
	insertMeetingTranscript = `
		INSERT INTO meeting_transcripts (meeting_id, full_text)
		VALUES ($1, $2)
		ON CONFLICT (meeting_id)
		DO UPDATE SET full_text = EXCLUDED.full_text, created_at = now()
	`
	insertMeetingSummary = `
		INSERT INTO meeting_summaries (meeting_id, summary)
		VALUES ($1, $2)
		ON CONFLICT (meeting_id)
		DO UPDATE SET summary = EXCLUDED.summary, created_at = now()
	`
	// Используется частичным индексом idx_meetings_status.
	selectActiveMeetings = `
		SELECT m.id, m.status, (t.id IS NOT NULL) AS has_transcript, (s.id IS NOT NULL) AS has_summary
		FROM meetings m
		LEFT JOIN meeting_transcripts t ON t.meeting_id = m.id
		LEFT JOIN meeting_summaries s ON s.meeting_id = m.id
		WHERE m.status IN ('created','processing','transcribed','summarized')
	`
)

func (r *MeetingRepository) ListActiveMeetings(ctx context.Context) ([]model.ActiveMeeting, error) {
	meetings := make([]model.ActiveMeeting, 0)
	rows, err := r.db.QueryContext(ctx, selectActiveMeetings)
	if err != nil {
		logger.Log.Error("error query active meetings", logger.Err(err))
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var meeting model.ActiveMeeting
		if err = rows.Scan(&meeting.ID, &meeting.Status, &meeting.HasTranscript, &meeting.HasSummary); err != nil {
			logger.Log.Error("error scan active meeting", logger.Err(err))
			return nil, err
		}
		meetings = append(meetings, meeting)
	}

	err = rows.Err()
	if err != nil {
		logger.Log.Error("error get active meetings", logger.Err(err))
		return nil, err
	}
	return meetings, nil
}

func (r *MeetingRepository) UpdateStatus(ctx context.Context, id uint64, status model.MeetingStatus, errorMessage *string) error {
	if _, err := r.db.ExecContext(ctx, updateMeetingStatus, id, status, errorMessage); err != nil {
		logger.Log.Error(
			"error update meeting status",
			slog.Uint64("id", id),
			slog.String("status", string(status)),
			logger.Err(err),
		)
		return err
	}
	return nil
}

func (r *MeetingRepository) SaveTranscript(ctx context.Context, meetingID uint64, text string) error {
	if _, err := r.db.ExecContext(ctx, insertMeetingTranscript, meetingID, text); err != nil {
		logger.Log.Error(
			"error save meeting transcript",
			slog.Uint64("meetingID", meetingID),
			logger.Err(err),
		)
		return err
	}
	return nil
}

func (r *MeetingRepository) SaveSummary(ctx context.Context, meetingID uint64, text string) error {
	if _, err := r.db.ExecContext(ctx, insertMeetingSummary, meetingID, text); err != nil {
		logger.Log.Error(
			"error save meeting summary",
			slog.Uint64("meetingID", meetingID),
			logger.Err(err),
		)
		return err
	}
	return nil
}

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

// SearchBySummary возвращает встречи пользователя, в саммари которых
// встречается подстрока query (без учёта регистра). Wildcards ILIKE
// экранируются, поэтому % и _ ищутся буквально.
func (r *MeetingRepository) SearchBySummary(ctx context.Context, userID uint64, query string) ([]model.MeetingEntity, error) {
	meetings := make([]model.MeetingEntity, 0)
	rows, err := r.db.QueryContext(ctx, selectMeetingsBySummarySubstring, userID, escapeILike(query))
	if err != nil {
		logger.Log.Error("error query meetings by summary", slog.Uint64("userID", userID), logger.Err(err))
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var meeting model.MeetingEntity
		if err = rows.Scan(&meeting.ID, &meeting.UserID, &meeting.Title, &meeting.Description, &meeting.AudioKey, &meeting.AudioSizeBytes, &meeting.AudioDurationS, &meeting.Status, &meeting.ErrorMessage, &meeting.CreatedAt, &meeting.UpdatedAt); err != nil {
			logger.Log.Error("error scan meeting by summary", slog.Uint64("userID", userID), logger.Err(err))
			return nil, err
		}
		meetings = append(meetings, meeting)
	}

	err = rows.Err()
	if err != nil {
		logger.Log.Error("error get meetings by summary", slog.Uint64("userID", userID), logger.Err(err))
		return nil, err
	}
	return meetings, nil
}

func escapeILike(s string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(s)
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

func (r *MeetingRepository) GetAudioKeyByID(ctx context.Context, id uint64) (string, error) {
	var audioKey string
	err := r.db.QueryRowContext(ctx, selectAudioKeyByID, id).Scan(&audioKey)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		logger.Log.Error(
			"error get audio key by meeting id",
			slog.Uint64("id", id),
			logger.Err(err),
		)
		return "", err
	}
	return audioKey, nil
}

// GetMeetingMetaByID возвращает title/description встречи по id,
// без проверки владельца.
func (r *MeetingRepository) GetMeetingMetaByID(ctx context.Context, id uint64) (string, *string, error) {
	var title string
	var description *string
	err := r.db.QueryRowContext(ctx, selectMeetingMetaByID, id).Scan(&title, &description)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil, ErrNotFound
		}
		logger.Log.Error(
			"error get meeting meta by id",
			slog.Uint64("id", id),
			logger.Err(err),
		)
		return "", nil, err
	}
	return title, description, nil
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

func (r *MeetingRepository) GetTranscriptByMeeting(ctx context.Context, meetingID uint64) (*model.MeetingTranscriptEntity, error) {
	var transcript model.MeetingTranscriptEntity
	err := r.db.QueryRowContext(ctx, selectTranscriptByMeeting, meetingID).Scan(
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
			"error get transcript by meeting",
			slog.Uint64("meetingID", meetingID),
			logger.Err(err),
		)
		return nil, err
	}

	return &transcript, nil
}

func (r *MeetingRepository) GetSummaryByMeeting(ctx context.Context, meetingID uint64) (*model.MeetingSummaryEntity, error) {
	var summary model.MeetingSummaryEntity
	err := r.db.QueryRowContext(ctx, selectSummaryByMeeting, meetingID).Scan(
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
			"error get summary by meeting",
			slog.Uint64("meetingID", meetingID),
			logger.Err(err),
		)
		return nil, err
	}

	return &summary, nil
}

func (r *MeetingRepository) GetSummaryByMeetingAndUser(ctx context.Context, meetingID, userID uint64) (*model.MeetingSummaryEntity, error) {
	var summary model.MeetingSummaryEntity
	err := r.db.QueryRowContext(ctx, selectSummaryByMeetingAndUser, meetingID, userID).Scan(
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
