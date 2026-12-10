package storage

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"uuid"

	"github.com/SlawaBE/go-final-diploma/internal/logger"
)

type LocalStorage struct {
	Path string
}

func NewLocalStorage(path string) (*LocalStorage, error) {
	if path == "" {
		return nil, fmt.Errorf("storage path is empty")
	}

	// Проверяем, существует ли путь
	info, err := os.Stat(path)
	switch {
	case err == nil:
		if !info.IsDir() {
			return nil, fmt.Errorf("storage path %q exists but is not a directory", path)
		}
	case os.IsNotExist(err):
		if err := os.MkdirAll(path, 0o755); err != nil {
			return nil, fmt.Errorf("failed to create storage dir %q: %w", path, err)
		}
	default:
		return nil, fmt.Errorf("failed to stat storage path %q: %w", path, err)
	}

	return &LocalStorage{
		Path: path,
	}, nil
}

func (s *LocalStorage) Save(r io.Reader) (string, error) {
	name := uuid.NewV4().String()

	dstPath := filepath.Join(s.Path, name)

	f, err := os.OpenFile(dstPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", fmt.Errorf("create file %q: %w", dstPath, err)
	}

	if _, err := io.Copy(f, r); err != nil {
		logClose("storage file", f.Close())
		logRemovePartial(dstPath)
		return "", fmt.Errorf("write file %q: %w", dstPath, err)
	}

	if err := f.Close(); err != nil {
		logRemovePartial(dstPath)
		return "", fmt.Errorf("close file %q: %w", dstPath, err)
	}

	return name, nil
}

func logClose(op string, err error) {
	if err != nil {
		logger.Log.Warn("close failed", "op", op, logger.Err(err))
	}
}

// logRemovePartial удаляет недописанный файл; ошибку удаления логируем,
// но не считаем её фатальной — основная ошибка уже вернётся вызывающему.
func logRemovePartial(path string) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		logger.Log.Warn("remove partial file failed", "path", path, logger.Err(err))
	}
}

// Load открывает файл по ключу для потокового чтения.
// Ключ — серверное имя файла (uuid без разделителей пути),
// любые пути и . / .. отклоняются как попытка path traversal.
func (s *LocalStorage) Load(key string) (io.ReadCloser, error) {
	if key == "" || key == "." || key == ".." || filepath.Base(key) != key || strings.ContainsAny(key, `/\`) {
		return nil, fmt.Errorf("invalid storage key %q", key)
	}

	f, err := os.Open(filepath.Join(s.Path, key))
	if err != nil {
		return nil, fmt.Errorf("open file %q: %w", key, err)
	}

	return f, nil
}
