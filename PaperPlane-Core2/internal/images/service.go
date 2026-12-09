package images

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/url"
	"paperplane/core2/internal/domain"
	"strings"
	"time"
)

const DefaultFolder = "默认文件夹"

type Image struct {
	ImageKey   int64
	ImageURL   string
	FolderName string
}
type Folder struct {
	FolderKey  int64
	FolderName string
	ImageCount int64
}
type Move struct {
	ImageURLs  []string
	FolderName string
}
type Repository interface {
	ListImages(context.Context, string) ([]Image, error)
	ListFolders(context.Context) ([]Folder, error)
	RegisterImage(context.Context, string, string) error
	DeleteImages(context.Context, []string) error
	CreateFolder(context.Context, string) error
	MoveImages(context.Context, []string, string) error
}
type File struct {
	Body        io.ReadCloser
	Size        int64
	ContentType string
}
type Storage interface {
	Put(context.Context, string, io.Reader, int64, string) error
	Delete(context.Context, string) error
	Open(context.Context, string) (File, error)
	URL(string) string
	Key(string) (string, bool)
}
type Service struct {
	repo           Repository
	storage        Storage
	maxBytes       int64
	cleanupTimeout time.Duration
}

func New(r Repository, s Storage, max int64) *Service {
	return &Service{repo: r, storage: s, maxBytes: max, cleanupTimeout: 10 * time.Second}
}
func folder(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		v = DefaultFolder
	}
	if e := domain.Text(v, 50, "folder"); e != nil {
		return "", e
	}
	return v, nil
}
func (s *Service) List(c context.Context, f string) ([]Image, error) {
	v, e := folder(f)
	if e != nil {
		return nil, e
	}
	return s.repo.ListImages(c, v)
}
func (s *Service) Folders(c context.Context) ([]Folder, error) { return s.repo.ListFolders(c) }
func (s *Service) CreateFolder(c context.Context, f string) error {
	v, e := folder(f)
	if e != nil {
		return e
	}
	return s.repo.CreateFolder(c, v)
}
func (s *Service) Move(c context.Context, v Move) error {
	f, e := folder(v.FolderName)
	if e != nil {
		return e
	}
	if len(v.ImageURLs) == 0 || len(v.ImageURLs) > 500 {
		return domain.Fail(domain.Invalid, "Select 1..500 images")
	}
	return s.repo.MoveImages(c, v.ImageURLs, f)
}
func (s *Service) Upload(c context.Context, f string, body io.Reader, size int64, mime string) (string, error) {
	f, e := folder(f)
	if e != nil {
		return "", e
	}
	if size <= 0 || size > s.maxBytes {
		return "", domain.Fail(domain.Invalid, "Invalid upload size")
	}
	ext, ok := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp", "image/avif": ".avif"}[mime]
	if !ok {
		return "", domain.Fail(domain.Invalid, "Unsupported image type")
	}
	id := make([]byte, 16)
	if _, e = rand.Read(id); e != nil {
		return "", e
	}
	key := hex.EncodeToString(id) + ext
	if e = s.storage.Put(c, key, body, size, mime); e != nil {
		return "", e
	}
	public := s.storage.URL(key)
	if e = s.repo.RegisterImage(c, public, f); e != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(c), s.cleanupTimeout)
		defer cancel()
		if cleanup := s.storage.Delete(cleanupCtx, key); cleanup != nil {
			return "", domain.Wrap(domain.Unavailable, "Image registration failed; uploaded file requires cleanup", errors.Join(e, cleanup))
		}
		return "", e
	}
	return public, nil
}
func (s *Service) Delete(c context.Context, urls []string) error {
	if len(urls) == 0 || len(urls) > 500 {
		return domain.Fail(domain.Invalid, "Select 1..500 images")
	}
	for _, v := range urls {
		u, e := url.Parse(v)
		if e != nil || len(v) > 300 || u.Scheme != "" && u.Scheme != "https" && u.Scheme != "http" {
			return domain.Fail(domain.Invalid, "Invalid image URL")
		}
	}
	if e := s.repo.DeleteImages(c, urls); e != nil {
		return e
	}
	// Database removal is authoritative. Retry is safe if external cleanup fails.
	for _, v := range urls {
		if key, owned := s.storage.Key(v); owned {
			if e := s.storage.Delete(c, key); e != nil {
				return domain.Wrap(domain.Unavailable, "Image records removed; retry deletion to complete file cleanup", e)
			}
		}
	}
	return nil
}
func (s *Service) Open(c context.Context, name string) (File, error) { return s.storage.Open(c, name) }
