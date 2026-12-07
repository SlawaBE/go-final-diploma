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
