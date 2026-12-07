package storage

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"uuid"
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
		_ = f.Close()
		_ = os.Remove(dstPath)
		return "", fmt.Errorf("write file %q: %w", dstPath, err)
	}

	if err := f.Close(); err != nil {
		_ = os.Remove(dstPath)
		return "", fmt.Errorf("close file %q: %w", dstPath, err)
	}

	return name, nil
}
