package repository_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/SlawaBE/go-final-diploma/internal/model"
	"github.com/SlawaBE/go-final-diploma/internal/repository"
)

func TestSaveUser_Success(t *testing.T) {
	// Инициализация логгера-заглушки, чтобы избежать nil pointer
	// (зависит от реализации вашего logger.Log — возможно, потребуется адаптер)

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	repo := repository.NewUserRepository(db)
	user := &model.User{Login: "test", PasswordHash: "hash"}

	mock.ExpectBegin()
	mock.ExpectPrepare("INSERT INTO users").
		ExpectQuery().
		WithArgs("test", "hash").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectCommit()

	err = repo.SaveUser(context.Background(), user)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if user.ID != 1 {
		t.Errorf("expected ID 1, got %d", user.ID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestSaveUser_PrepareError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	repo := repository.NewUserRepository(db)
	user := &model.User{Login: "test", PasswordHash: "hash"}

	mock.ExpectBegin()
	mock.ExpectPrepare("INSERT INTO users").WillReturnError(errors.New("prepare failed"))
	mock.ExpectRollback()

	err = repo.SaveUser(context.Background(), user)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestGetUserByLogin_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	repo := repository.NewUserRepository(db)

	mock.ExpectQuery("SELECT id, login, password_hash FROM users WHERE login = \\$1").
		WithArgs("test").
		WillReturnRows(sqlmock.NewRows([]string{"id", "login", "password_hash"}).AddRow(1, "test", "hash"))

	user, err := repo.GetUserByLogin(context.Background(), "test")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if user.ID != 1 || user.Login != "test" || user.PasswordHash != "hash" {
		t.Errorf("unexpected user: %+v", user)
	}
}

func TestGetUserByLogin_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create mock: %v", err)
	}
	defer db.Close()

	repo := repository.NewUserRepository(db)

	mock.ExpectQuery("SELECT id, login, password_hash FROM users WHERE login = \\$1").
		WithArgs("nonexistent").
		WillReturnError(sql.ErrNoRows)

	_, err = repo.GetUserByLogin(context.Background(), "nonexistent")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
