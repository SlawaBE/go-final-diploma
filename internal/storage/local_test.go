package storage

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func newTestStorage(t *testing.T) *LocalStorage {
	t.Helper()
	s, err := NewLocalStorage(t.TempDir())
	if err != nil {
		t.Fatalf("не удалось создать хранилище: %v", err)
	}
	return s
}

func TestLocalStorage_SaveLoadRoundtrip(t *testing.T) {
	s := newTestStorage(t)

	content := []byte("аудио-байты для теста")
	key, err := s.Save(bytes.NewReader(content))
	if err != nil {
		t.Fatalf("Save: unexpected error: %v", err)
	}
	if key == "" {
		t.Fatal("Save: пустой ключ")
	}

	rc, err := s.Load(key)
	if err != nil {
		t.Fatalf("Load: unexpected error: %v", err)
	}
	defer rc.Close()

	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("ReadAll: unexpected error: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Errorf("ожидалось %q, получено %q", content, got)
	}
}

func TestLocalStorage_LoadMissingKey(t *testing.T) {
	s := newTestStorage(t)

	_, err := s.Load("no-such-file")
	if err == nil {
		t.Fatal("ожидалась ошибка для несуществующего файла")
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("ожидалась ошибка not exist, получено: %v", err)
	}
}

func TestLocalStorage_LoadRejectsTraversal(t *testing.T) {
	s := newTestStorage(t)

	for _, key := range []string{"", "..", "../outside", "a/b", `a\b`, "./file", "/etc/passwd"} {
		_, err := s.Load(key)
		if err == nil {
			t.Errorf("ключ %q должен отклоняться", key)
		}
	}
}

func TestLocalStorage_LoadDoesNotEscapeStorageDir(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(dir, "secret.txt")
	if err := os.WriteFile(outside, []byte("секрет"), 0o600); err != nil {
		t.Fatal(err)
	}

	s := newTestStorage(t)
	_, err := s.Load("../secret.txt")
	if err == nil {
		t.Fatal("загрузка файла вне хранилища должна отклоняться")
	}
}
