package images

import (
	"context"
	"errors"
	"io"
	"paperplane/core2/internal/domain"
	"strings"
	"testing"
	"time"
)

type testRepo struct {
	err    error
	events *[]string
}

func (r testRepo) ListImages(context.Context, string) ([]Image, error) { return nil, nil }
func (r testRepo) ListFolders(context.Context) ([]Folder, error)       { return nil, nil }
func (r testRepo) CreateFolder(context.Context, string) error          { return nil }
func (r testRepo) MoveImages(context.Context, []string, string) error  { return nil }
func (r testRepo) RegisterImage(context.Context, string, string) error {
	*r.events = append(*r.events, "register")
	return r.err
}
func (r testRepo) DeleteImages(context.Context, []string) error {
	*r.events = append(*r.events, "record-delete")
	return r.err
}

type testStorage struct {
	events            *[]string
	putErr, deleteErr error
	cleanupCancelled  bool
	deleteHook        func(context.Context) error
}

func (s *testStorage) Put(context.Context, string, io.Reader, int64, string) error {
	*s.events = append(*s.events, "put")
	return s.putErr
}
func (s *testStorage) Delete(c context.Context, _ string) error {
	*s.events = append(*s.events, "file-delete")
	s.cleanupCancelled = c.Err() != nil
	if s.deleteHook != nil {
		return s.deleteHook(c)
	}
	return s.deleteErr
}

func TestCompensationHasAFiniteDeadline(t *testing.T) {
	var events []string
	storage := &testStorage{events: &events, deleteHook: func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }}
	s := New(testRepo{events: &events, err: errors.New("registration failed")}, storage, 1024)
	s.cleanupTimeout = 10 * time.Millisecond
	started := time.Now()
	_, e := s.Upload(context.Background(), "test", strings.NewReader("png"), 3, "image/png")
	if !errors.Is(e, context.DeadlineExceeded) || time.Since(started) > time.Second {
		t.Fatal("compensation failed to stop at deadline", e)
	}
}
func (s *testStorage) Open(context.Context, string) (File, error) { return File{}, nil }
func (s *testStorage) URL(k string) string                        { return "/uploads/" + k }
func (s *testStorage) Key(v string) (string, bool) {
	return strings.TrimPrefix(v, "/uploads/"), strings.HasPrefix(v, "/uploads/")
}
func TestRegistrationFailureCompensatesEvenAfterCancellation(t *testing.T) {
	var events []string
	failure := errors.New("database unavailable")
	storage := &testStorage{events: &events}
	s := New(testRepo{err: failure, events: &events}, storage, 1024)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := s.Upload(ctx, "test", strings.NewReader("png"), 3, "image/png"); !errors.Is(e, failure) {
		t.Fatal(e)
	}
	if strings.Join(events, ",") != "put,register,file-delete" || storage.cleanupCancelled {
		t.Fatal("compensation ordering/cancellation incorrect", events)
	}
}
func TestUploadStorageFailureDoesNotRegisterAndCleanupFailureIsVisible(t *testing.T) {
	var events []string
	storage := &testStorage{events: &events, putErr: errors.New("storage full")}
	s := New(testRepo{events: &events}, storage, 1024)
	_, e := s.Upload(context.Background(), "test", strings.NewReader("png"), 3, "image/png")
	if e == nil || strings.Join(events, ",") != "put" {
		t.Fatal("failed upload registered")
	}
	events = nil
	failure := errors.New("cannot remove file")
	storage.putErr = nil
	storage.deleteErr = failure
	s.repo = testRepo{events: &events, err: errors.New("database unavailable")}
	_, e = s.Upload(context.Background(), "test", strings.NewReader("png"), 3, "image/png")
	var problem *domain.Error
	if !errors.As(e, &problem) || problem.Kind != domain.Unavailable || !errors.Is(e, failure) {
		t.Fatal("cleanup failure/cause lost", e)
	}
}
func TestDeleteRetriesStorageCleanupAndNeverTouchesForeignObjects(t *testing.T) {
	var events []string
	storage := &testStorage{events: &events, deleteErr: errors.New("temporary storage failure")}
	s := New(testRepo{events: &events}, storage, 1024)
	urls := []string{"/uploads/owned.png", "https://other.example/foreign.png"}
	if e := s.Delete(context.Background(), urls); e == nil {
		t.Fatal("cleanup failure hidden")
	}
	storage.deleteErr = nil
	if e := s.Delete(context.Background(), urls); e != nil {
		t.Fatal(e)
	}
	if strings.Join(events, ",") != "record-delete,file-delete,record-delete,file-delete" {
		t.Fatal("foreign storage touched/order incorrect", events)
	}
	events = nil
	s.repo = testRepo{events: &events, err: errors.New("database unavailable")}
	if e := s.Delete(context.Background(), urls); e == nil || strings.Join(events, ",") != "record-delete" {
		t.Fatal("files deleted after failed transaction")
	}
}
