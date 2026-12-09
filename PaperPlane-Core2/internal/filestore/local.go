package filestore

import (
	"context"
	"io"
	"os"
	"paperplane/core2/internal/domain"
	"paperplane/core2/internal/images"
	"strings"
)

type Local struct{ root *os.Root }

func NewLocal(path string) (*Local, error) {
	if e := os.MkdirAll(path, 0750); e != nil {
		return nil, e
	}
	r, e := os.OpenRoot(path)
	return &Local{r}, e
}
func (s *Local) Close() error { return s.root.Close() }
func validKey(v string) bool {
	return v != "" && len(v) <= 200 && !strings.HasPrefix(v, ".") && !strings.ContainsAny(v, "/\\\x00")
}
func (s *Local) URL(key string) string { return "/uploads/" + key }
func (s *Local) Key(v string) (string, bool) {
	v = strings.TrimPrefix(v, "/")
	if !strings.HasPrefix(v, "uploads/") {
		return "", false
	}
	key := strings.TrimPrefix(v, "uploads/")
	return key, validKey(key)
}
func (s *Local) Put(ctx context.Context, key string, r io.Reader, size int64, mime string) error {
	if !validKey(key) {
		return domain.Fail(domain.Invalid, "Invalid file name")
	}
	f, e := s.root.OpenFile(key, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0640)
	if e != nil {
		return e
	}
	n, copyErr := io.Copy(f, io.LimitReader(&contextReader{ctx, r}, size+1))
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil || n != size {
		_ = s.root.Remove(key)
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		return domain.Fail(domain.Invalid, "Upload size mismatch")
	}
	return nil
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r *contextReader) Read(p []byte) (int, error) {
	if e := r.ctx.Err(); e != nil {
		return 0, e
	}
	return r.r.Read(p)
}
func (s *Local) Delete(ctx context.Context, key string) error {
	if !validKey(key) {
		return domain.Fail(domain.Invalid, "Invalid file name")
	}
	e := s.root.Remove(key)
	if os.IsNotExist(e) {
		return nil
	}
	return e
}
func (s *Local) Open(ctx context.Context, key string) (images.File, error) {
	if !validKey(key) {
		return images.File{}, domain.Fail(domain.Missing, "File not found")
	}
	f, e := s.root.Open(key)
	if e != nil {
		return images.File{}, domain.Fail(domain.Missing, "File not found")
	}
	stat, e := f.Stat()
	if e != nil || !stat.Mode().IsRegular() {
		f.Close()
		return images.File{}, domain.Fail(domain.Missing, "File not found")
	}
	prefix := make([]byte, 8<<10)
	n, readErr := io.ReadFull(f, prefix)
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		f.Close()
		return images.File{}, readErr
	}
	_, e = f.Seek(0, 0)
	if e != nil {
		f.Close()
		return images.File{}, e
	}
	return images.File{Body: f, Size: stat.Size(), ContentType: contentType(prefix[:n])}, nil
}
