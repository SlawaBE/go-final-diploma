package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/SlawaBE/go-final-diploma/internal/model"
)

func newTestRepo(t *testing.T) (*MeetingRepository, sqlmock.Sqlmock, func()) {
	t.Helper()

	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatalf("не удалось создать sqlmock: %v", err)
	}

	repo := NewMeetingRepository(db)
	cleanup := func() { _ = db.Close() }
	return repo, mock, cleanup
}

func TestMeetingRepository_ListByUser_Success(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	userID := uint64(42)

	rows := sqlmock.NewRows([]string{
		"id", "user_id", "title", "description", "audio_key",
		"audio_size_bytes", "audio_duration_s", "status",
		"error_message", "created_at", "updated_at",
	}).
		AddRow(1, userID, "Встреча 1", "описание", "key-1", int64(1024), int32(60), "created", nil, nil, nil).
		AddRow(2, userID, "Встреча 2", nil, "key-2", int64(2048), int32(120), "completed", nil, nil, nil)

	mock.ExpectQuery(selectMeetingByUser).
		WithArgs(userID).
		WillReturnRows(rows)

	meetings, err := repo.ListByUser(ctx, userID)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(meetings) != 2 {
		t.Fatalf("ожидалось 2 встречи, получено %d", len(meetings))
	}
	if meetings[0].ID != 1 || meetings[1].ID != 2 {
		t.Errorf("неверные ID: %+v", meetings)
	}
	if meetings[0].Title != "Встреча 1" || meetings[1].Status != model.MeetingStatusCompleted {
		t.Errorf("неверные данные встреч: %+v", meetings)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_ListByUser_Empty(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	userID := uint64(7)

	rows := sqlmock.NewRows([]string{
		"id", "user_id", "title", "description", "audio_key",
		"audio_size_bytes", "audio_duration_s", "status",
		"error_message", "created_at", "updated_at",
	})

	mock.ExpectQuery(selectMeetingByUser).
		WithArgs(userID).
		WillReturnRows(rows)

	meetings, err := repo.ListByUser(ctx, userID)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if meetings == nil {
		t.Fatal("ожидался не nil слайс")
	}
	if len(meetings) != 0 {
		t.Fatalf("ожидался пустой список, получено %d", len(meetings))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_ListByUser_QueryError(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	userID := uint64(1)
	dbErr := errors.New("boom")

	mock.ExpectQuery(selectMeetingByUser).
		WithArgs(userID).
		WillReturnError(dbErr)

	meetings, err := repo.ListByUser(ctx, userID)
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if !errors.Is(err, dbErr) {
		t.Errorf("ожидалась исходная ошибка, получено: %v", err)
	}
	if meetings != nil {
		t.Errorf("ожидался nil, получено: %+v", meetings)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_ListByUser_ScanError(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	userID := uint64(1)

	rows := sqlmock.NewRows([]string{
		"id", "user_id", "title", "description", "audio_key",
		"audio_size_bytes", "audio_duration_s", "status",
		"error_message", "created_at", "updated_at",
	}).AddRow("not-an-int", userID, "t", nil, "k", int64(1), int32(1), "created", nil, nil, nil)

	mock.ExpectQuery(selectMeetingByUser).
		WithArgs(userID).
		WillReturnRows(rows)

	meetings, err := repo.ListByUser(ctx, userID)
	if err == nil {
		t.Fatal("ожидалась ошибка Scan")
	}
	if meetings != nil {
		t.Errorf("ожидался nil, получено: %+v", meetings)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

// ---------- Create ----------

func TestMeetingRepository_Create_Success(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	desc := "описание"
	size := int64(4096)
	req := model.CreateMeetingRequest{
		UserID:         10,
		Title:          "Новая встреча",
		Description:    &desc,
		AudioKey:       "audio/10/file.mp3",
		AudioSizeBytes: &size,
	}

	mock.ExpectQuery(insertMeeting).
		WithArgs(req.UserID, req.Title, req.Description, req.AudioKey, req.AudioSizeBytes, model.MeetingStatusCreated).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(uint64(99)))

	id, err := repo.Create(ctx, req)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if id != 99 {
		t.Errorf("ожидался id=99, получено %d", id)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_Create_Error(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	dbErr := errors.New("insert failed")
	req := model.CreateMeetingRequest{
		UserID:   1,
		Title:    "t",
		AudioKey: "k",
	}

	mock.ExpectQuery(insertMeeting).
		WithArgs(req.UserID, req.Title, req.Description, req.AudioKey, req.AudioSizeBytes, model.MeetingStatusCreated).
		WillReturnError(dbErr)

	id, err := repo.Create(ctx, req)
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if !errors.Is(err, dbErr) {
		t.Errorf("ожидалась исходная ошибка, получено: %v", err)
	}
	if id != 0 {
		t.Errorf("ожидался id=0, получено %d", id)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

// ---------- GetByIDAndUser ----------

func TestMeetingRepository_GetByIDAndUser_Success(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	id, userID := uint64(5), uint64(3)

	rows := sqlmock.NewRows([]string{
		"id", "user_id", "title", "description", "audio_key",
		"audio_size_bytes", "audio_duration_s", "status",
		"error_message", "created_at", "updated_at",
	}).AddRow(id, userID, "Заголовок", "описание", "key", int64(1024), int32(30), "processing", nil, nil, nil)

	mock.ExpectQuery(selectMeetingByIDAndUser).
		WithArgs(id, userID).
		WillReturnRows(rows)

	meeting, err := repo.GetByIDAndUser(ctx, id, userID)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if meeting == nil {
		t.Fatal("ожидалась встреча, получен nil")
	}
	if meeting.ID != id || meeting.UserID != userID {
		t.Errorf("неверные ID: %+v", meeting)
	}
	if meeting.Status != model.MeetingStatusProcessing {
		t.Errorf("неверный статус: %v", meeting.Status)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_GetByIDAndUser_NotFound(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	id, userID := uint64(1), uint64(2)

	mock.ExpectQuery(selectMeetingByIDAndUser).
		WithArgs(id, userID).
		WillReturnError(sql.ErrNoRows)

	meeting, err := repo.GetByIDAndUser(ctx, id, userID)
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("ожидалась ErrNotFound, получено: %v", err)
	}
	if meeting != nil {
		t.Errorf("ожидался nil, получено: %+v", meeting)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_ListActiveMeetings_Success(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()

	rows := sqlmock.NewRows([]string{"id", "status", "has_transcript", "has_summary"}).
		AddRow(uint64(1), "created", false, false).
		AddRow(uint64(2), "processing", true, false).
		AddRow(uint64(3), "summarized", true, true)

	mock.ExpectQuery(selectActiveMeetings).
		WillReturnRows(rows)

	meetings, err := repo.ListActiveMeetings(ctx)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(meetings) != 3 {
		t.Fatalf("ожидалось 3 встречи, получено %d", len(meetings))
	}

	if meetings[0].ID != 1 || meetings[0].Status != model.MeetingStatusCreated ||
		meetings[0].HasTranscript || meetings[0].HasSummary {
		t.Errorf("неверные данные первой встречи: %+v", meetings[0])
	}
	if meetings[1].ID != 2 || !meetings[1].HasTranscript || meetings[1].HasSummary {
		t.Errorf("неверные данные второй встречи: %+v", meetings[1])
	}
	if meetings[2].ID != 3 || !meetings[2].HasTranscript || !meetings[2].HasSummary {
		t.Errorf("неверные данные третьей встречи: %+v", meetings[2])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_ListActiveMeetings_Empty(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()

	mock.ExpectQuery(selectActiveMeetings).
		WillReturnRows(sqlmock.NewRows([]string{"id", "status", "has_transcript", "has_summary"}))

	meetings, err := repo.ListActiveMeetings(ctx)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if meetings == nil {
		t.Fatal("ожидался не nil слайс")
	}
	if len(meetings) != 0 {
		t.Fatalf("ожидался пустой список, получено %d", len(meetings))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_ListActiveMeetings_QueryError(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	dbErr := errors.New("db down")

	mock.ExpectQuery(selectActiveMeetings).
		WillReturnError(dbErr)

	meetings, err := repo.ListActiveMeetings(ctx)
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if !errors.Is(err, dbErr) {
		t.Errorf("ожидалась исходная ошибка, получено: %v", err)
	}
	if meetings != nil {
		t.Errorf("ожидался nil, получено: %+v", meetings)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_UpdateStatus_Success(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	id := uint64(5)

	mock.ExpectExec(updateMeetingStatus).
		WithArgs(id, model.MeetingStatusCompleted, nil).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := repo.UpdateStatus(ctx, id, model.MeetingStatusCompleted, nil)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_UpdateStatus_WithErrorMessage(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	id := uint64(6)
	errMessage := "transcribe failed"

	mock.ExpectExec(updateMeetingStatus).
		WithArgs(id, model.MeetingStatusFailed, errMessage).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := repo.UpdateStatus(ctx, id, model.MeetingStatusFailed, &errMessage)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_UpdateStatus_Error(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	id := uint64(7)
	dbErr := errors.New("update failed")

	mock.ExpectExec(updateMeetingStatus).
		WithArgs(id, model.MeetingStatusProcessing, nil).
		WillReturnError(dbErr)

	err := repo.UpdateStatus(ctx, id, model.MeetingStatusProcessing, nil)
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if !errors.Is(err, dbErr) {
		t.Errorf("ожидалась исходная ошибка, получено: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_SaveTranscript_Success(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	meetingID := uint64(42)
	text := "полный текст транскрипции"

	mock.ExpectExec(insertMeetingTranscript).
		WithArgs(meetingID, text).
		WillReturnResult(sqlmock.NewResult(1, 1))

	err := repo.SaveTranscript(ctx, meetingID, text)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_SaveTranscript_Error(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	dbErr := errors.New("insert failed")

	mock.ExpectExec(insertMeetingTranscript).
		WithArgs(uint64(1), "text").
		WillReturnError(dbErr)

	err := repo.SaveTranscript(ctx, 1, "text")
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if !errors.Is(err, dbErr) {
		t.Errorf("ожидалась исходная ошибка, получено: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_SaveSummary_Success(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	meetingID := uint64(43)
	summary := "краткая выжимка"

	mock.ExpectExec(insertMeetingSummary).
		WithArgs(meetingID, summary).
		WillReturnResult(sqlmock.NewResult(1, 1))

	err := repo.SaveSummary(ctx, meetingID, summary)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_SaveSummary_Error(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	dbErr := errors.New("insert failed")

	mock.ExpectExec(insertMeetingSummary).
		WithArgs(uint64(1), "text").
		WillReturnError(dbErr)

	err := repo.SaveSummary(ctx, 1, "text")
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if !errors.Is(err, dbErr) {
		t.Errorf("ожидалась исходная ошибка, получено: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_GetTranscriptByMeeting_Success(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	meetingID := uint64(11)

	rows := sqlmock.NewRows([]string{"id", "meeting_id", "full_text", "created_at"}).
		AddRow(7, meetingID, "текст транскрипции", nil)

	mock.ExpectQuery(selectTranscriptByMeeting).
		WithArgs(meetingID).
		WillReturnRows(rows)

	transcript, err := repo.GetTranscriptByMeeting(ctx, meetingID)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if transcript == nil {
		t.Fatal("ожидался транскрипт, получен nil")
	}
	if transcript.ID != 7 || transcript.MeetingID != meetingID {
		t.Errorf("неверные поля: %+v", transcript)
	}
	if transcript.FullText != "текст транскрипции" {
		t.Errorf("неверный текст: %q", transcript.FullText)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_GetTranscriptByMeeting_NotFound(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	meetingID := uint64(12)

	mock.ExpectQuery(selectTranscriptByMeeting).
		WithArgs(meetingID).
		WillReturnError(sql.ErrNoRows)

	transcript, err := repo.GetTranscriptByMeeting(ctx, meetingID)
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("ожидалась ErrNotFound, получено: %v", err)
	}
	if transcript != nil {
		t.Errorf("ожидался nil, получено: %+v", transcript)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_GetTranscriptByMeeting_DBError(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	meetingID := uint64(13)
	dbErr := errors.New("db down")

	mock.ExpectQuery(selectTranscriptByMeeting).
		WithArgs(meetingID).
		WillReturnError(dbErr)

	transcript, err := repo.GetTranscriptByMeeting(ctx, meetingID)
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if errors.Is(err, ErrNotFound) {
		t.Errorf("ErrNotFound не должна возвращаться для прочих ошибок БД")
	}
	if !errors.Is(err, dbErr) {
		t.Errorf("ожидалась исходная ошибка, получено: %v", err)
	}
	if transcript != nil {
		t.Errorf("ожидался nil, получено: %+v", transcript)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_GetSummaryByMeeting_Success(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	meetingID := uint64(21)

	rows := sqlmock.NewRows([]string{"id", "meeting_id", "summary", "created_at"}).
		AddRow(9, meetingID, "выжимка", nil)

	mock.ExpectQuery(selectSummaryByMeeting).
		WithArgs(meetingID).
		WillReturnRows(rows)

	summary, err := repo.GetSummaryByMeeting(ctx, meetingID)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if summary == nil {
		t.Fatal("ожидалась выжимка, получен nil")
	}
	if summary.ID != 9 || summary.MeetingID != meetingID {
		t.Errorf("неверные поля: %+v", summary)
	}
	if summary.Summary != "выжимка" {
		t.Errorf("неверный текст: %q", summary.Summary)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_GetSummaryByMeeting_NotFound(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	meetingID := uint64(22)

	mock.ExpectQuery(selectSummaryByMeeting).
		WithArgs(meetingID).
		WillReturnError(sql.ErrNoRows)

	summary, err := repo.GetSummaryByMeeting(ctx, meetingID)
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("ожидалась ErrNotFound, получено: %v", err)
	}
	if summary != nil {
		t.Errorf("ожидался nil, получено: %+v", summary)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_GetSummaryByMeeting_DBError(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	meetingID := uint64(23)
	dbErr := errors.New("db down")

	mock.ExpectQuery(selectSummaryByMeeting).
		WithArgs(meetingID).
		WillReturnError(dbErr)

	summary, err := repo.GetSummaryByMeeting(ctx, meetingID)
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if errors.Is(err, ErrNotFound) {
		t.Errorf("ErrNotFound не должна возвращаться для прочих ошибок БД")
	}
	if !errors.Is(err, dbErr) {
		t.Errorf("ожидалась исходная ошибка, получено: %v", err)
	}
	if summary != nil {
		t.Errorf("ожидался nil, получено: %+v", summary)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_GetSummaryByMeetingAndUser_Success(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	meetingID, userID := uint64(31), uint64(3)

	rows := sqlmock.NewRows([]string{"id", "meeting_id", "summary", "created_at"}).
		AddRow(15, meetingID, "выжимка пользователя", nil)

	mock.ExpectQuery(selectSummaryByMeetingAndUser).
		WithArgs(meetingID, userID).
		WillReturnRows(rows)

	summary, err := repo.GetSummaryByMeetingAndUser(ctx, meetingID, userID)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if summary == nil {
		t.Fatal("ожидалась выжимка, получен nil")
	}
	if summary.MeetingID != meetingID || summary.Summary != "выжимка пользователя" {
		t.Errorf("неверные поля: %+v", summary)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_GetSummaryByMeetingAndUser_NotFound(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	meetingID, userID := uint64(32), uint64(4)

	mock.ExpectQuery(selectSummaryByMeetingAndUser).
		WithArgs(meetingID, userID).
		WillReturnError(sql.ErrNoRows)

	summary, err := repo.GetSummaryByMeetingAndUser(ctx, meetingID, userID)
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("ожидалась ErrNotFound, получено: %v", err)
	}
	if summary != nil {
		t.Errorf("ожидался nil, получено: %+v", summary)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_GetByIDAndUser_DBError(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	id, userID := uint64(1), uint64(2)
	dbErr := errors.New("db down")

	mock.ExpectQuery(selectMeetingByIDAndUser).
		WithArgs(id, userID).
		WillReturnError(dbErr)

	meeting, err := repo.GetByIDAndUser(ctx, id, userID)
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if errors.Is(err, ErrNotFound) {
		t.Errorf("ErrNotFound не должна возвращаться для прочих ошибок БД")
	}
	if !errors.Is(err, dbErr) {
		t.Errorf("ожидалась исходная ошибка, получено: %v", err)
	}
	if meeting != nil {
		t.Errorf("ожидался nil, получено: %+v", meeting)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

// ---------- SearchBySummary ----------

func TestMeetingRepository_SearchBySummary_Success(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	userID := uint64(42)

	rows := sqlmock.NewRows([]string{
		"id", "user_id", "title", "description", "audio_key",
		"audio_size_bytes", "audio_duration_s", "status",
		"error_message", "created_at", "updated_at",
	}).AddRow(1, userID, "Встреча 1", "описание", "key-1", int64(1024), int32(60), "completed", nil, nil, nil)

	mock.ExpectQuery(selectMeetingsBySummarySubstring).
		WithArgs(userID, "проект").
		WillReturnRows(rows)

	meetings, err := repo.SearchBySummary(ctx, userID, "проект")
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(meetings) != 1 {
		t.Fatalf("ожидалась 1 встреча, получено %d", len(meetings))
	}
	if meetings[0].ID != 1 || meetings[0].Status != model.MeetingStatusCompleted {
		t.Errorf("неверные данные встречи: %+v", meetings[0])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_SearchBySummary_EscapesWildcards(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	userID := uint64(42)

	rows := sqlmock.NewRows([]string{
		"id", "user_id", "title", "description", "audio_key",
		"audio_size_bytes", "audio_duration_s", "status",
		"error_message", "created_at", "updated_at",
	})

	mock.ExpectQuery(selectMeetingsBySummarySubstring).
		WithArgs(userID, `50\%\_\\`).
		WillReturnRows(rows)

	meetings, err := repo.SearchBySummary(ctx, userID, `50%_\`)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(meetings) != 0 {
		t.Errorf("ожидался пустой результат, получено %d", len(meetings))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_SearchBySummary_DBError(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	userID := uint64(7)
	dbErr := errors.New("db down")

	mock.ExpectQuery(selectMeetingsBySummarySubstring).
		WithArgs(userID, "запрос").
		WillReturnError(dbErr)

	meetings, err := repo.SearchBySummary(ctx, userID, "запрос")
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if !errors.Is(err, dbErr) {
		t.Errorf("ожидалась исходная ошибка, получено: %v", err)
	}
	if meetings != nil {
		t.Errorf("ожидался nil, получено: %+v", meetings)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}
