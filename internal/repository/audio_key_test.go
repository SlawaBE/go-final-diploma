package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestMeetingRepository_GetAudioKeyByID_Success(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	meetingID := uint64(21)

	rows := sqlmock.NewRows([]string{"audio_key"}).AddRow("audio-key-21")

	mock.ExpectQuery(selectAudioKeyByID).
		WithArgs(meetingID).
		WillReturnRows(rows)

	audioKey, err := repo.GetAudioKeyByID(ctx, meetingID)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if audioKey != "audio-key-21" {
		t.Errorf("ожидался ключ %q, получен %q", "audio-key-21", audioKey)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_GetAudioKeyByID_NotFound(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	meetingID := uint64(22)

	mock.ExpectQuery(selectAudioKeyByID).
		WithArgs(meetingID).
		WillReturnError(sql.ErrNoRows)

	audioKey, err := repo.GetAudioKeyByID(ctx, meetingID)
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("ожидалась ErrNotFound, получено: %v", err)
	}
	if audioKey != "" {
		t.Errorf("ожидался пустой ключ, получен %q", audioKey)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}

func TestMeetingRepository_GetAudioKeyByID_DBError(t *testing.T) {
	repo, mock, cleanup := newTestRepo(t)
	defer cleanup()

	ctx := context.Background()
	meetingID := uint64(23)
	dbErr := errors.New("db down")

	mock.ExpectQuery(selectAudioKeyByID).
		WithArgs(meetingID).
		WillReturnError(dbErr)

	_, err := repo.GetAudioKeyByID(ctx, meetingID)
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	if errors.Is(err, ErrNotFound) {
		t.Errorf("ErrNotFound не должна возвращаться для прочих ошибок БД")
	}
	if !errors.Is(err, dbErr) {
		t.Errorf("ожидалась исходная ошибка, получено: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("ожидания не выполнены: %v", err)
	}
}
