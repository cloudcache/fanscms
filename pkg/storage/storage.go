package storage

import (
	"io"
	"os"
	"path/filepath"
)

// Storage abstracts file storage operations.
type Storage interface {
	Save(path string, data []byte) error
	Read(path string) ([]byte, error)
	Delete(path string) error
	Exists(path string) bool
	URL(path string) string
}

// LocalStorage implements Storage using the local filesystem.
type LocalStorage struct {
	BasePath string
	BaseURL  string
}

func NewLocalStorage(basePath, baseURL string) *LocalStorage {
	return &LocalStorage{BasePath: basePath, BaseURL: baseURL}
}

func (s *LocalStorage) Save(path string, data []byte) error {
	full := filepath.Join(s.BasePath, path)
	dir := filepath.Dir(full)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return os.WriteFile(full, data, 0644)
}

func (s *LocalStorage) SaveReader(path string, reader io.Reader) error {
	full := filepath.Join(s.BasePath, path)
	dir := filepath.Dir(full)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.Create(full)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, reader)
	return err
}

func (s *LocalStorage) Read(path string) ([]byte, error) {
	full := filepath.Join(s.BasePath, path)
	return os.ReadFile(full)
}

func (s *LocalStorage) Delete(path string) error {
	full := filepath.Join(s.BasePath, path)
	return os.Remove(full)
}

func (s *LocalStorage) Exists(path string) bool {
	full := filepath.Join(s.BasePath, path)
	_, err := os.Stat(full)
	return err == nil
}

func (s *LocalStorage) URL(path string) string {
	return s.BaseURL + "/" + path
}
