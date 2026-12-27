package blob

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Store abstracts object storage (local filesystem by default, S3/MinIO at scale).
type Store interface {
	Put(key string, r io.Reader) error
	Get(key string) (io.ReadCloser, int64, error)
	Delete(key string) error
	PublicURL(key string) string
}

// LocalFSStore persists uploaded floorplans, videos, and thumbnails on local disk.
type LocalFSStore struct {
	baseDir string
}

// NewLocalFSStore creates a local storage backend rooted at baseDir.
func NewLocalFSStore(baseDir string) (*LocalFSStore, error) {
	abs, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	return &LocalFSStore{baseDir: abs}, nil
}

func (s *LocalFSStore) safePath(key string) (string, error) {
	clean := filepath.Clean(strings.TrimLeft(key, "/\\"))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid blob key: %q", key)
	}
	target := filepath.Join(s.baseDir, clean)
	if !strings.HasPrefix(target, s.baseDir+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes base directory: %q", key)
	}
	return target, nil
}

func (s *LocalFSStore) Put(key string, r io.Reader) error {
	target, err := s.safePath(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	f, err := os.Create(target)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := io.Copy(f, r); err != nil {
		return err
	}
	return nil
}

func (s *LocalFSStore) Get(key string) (io.ReadCloser, int64, error) {
	target, err := s.safePath(key)
	if err != nil {
		return nil, 0, err
	}
	f, err := os.Open(target)
	if err != nil {
		return nil, 0, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, 0, err
	}
	return f, info.Size(), nil
}

func (s *LocalFSStore) Delete(key string) error {
	target, err := s.safePath(key)
	if err != nil {
		return err
	}
	if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *LocalFSStore) PublicURL(key string) string {
	if key == "" {
		return ""
	}
	return "/media/" + strings.TrimLeft(filepath.ToSlash(key), "/")
}
