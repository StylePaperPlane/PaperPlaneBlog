package fileaudit

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fixture struct {
	objects       []Object
	refs          map[string]bool
	registrations []Registration
	exists        map[string]bool
	fail          bool
	locked        bool
}

func (f *fixture) Walk(ctx context.Context, visit func([]Object) error) error {
	if e := visit(f.objects); e != nil {
		return e
	}
	if f.fail {
		return errors.New("inventory failed")
	}
	return nil
}
func (f *fixture) Key(url string) (string, bool) {
	if len(url) > 1 && url[0] == '/' {
		return url[1:], true
	}
	return "", false
}
func (f *fixture) Exists(context.Context, string) (bool, error) { return f.exists["late.png"], nil }
func (f *fixture) ReferencedFiles(context.Context, []string) (map[string]bool, error) {
	return f.refs, nil
}
func (f *fixture) ImageRegistrations(context.Context, int64, int) ([]Registration, error) {
	return f.registrations, nil
}
func (f *fixture) WithFileAuditLock(ctx context.Context, fn func(context.Context) error) (bool, error) {
	if f.locked {
		return false, nil
	}
	return true, fn(ctx)
}
func TestReadOnlyAuditGraceReferencesAndLateUploads(t *testing.T) {
	now := time.Now().UTC()
	old := now.Add(-48 * time.Hour)
	f := &fixture{objects: []Object{{"orphan.png", old}, {"inline.png", old}, {"uploading.png", now}, {"unknown-time.png", time.Time{}}}, refs: map[string]bool{"inline.png": true}, registrations: []Registration{{1, "/gone.png"}, {2, "https://external.example/a.png"}}}
	r, acquired, e := New(f, f, f).Run(context.Background(), now)
	if e != nil || !acquired || r.Scanned != 4 || r.Recent != 2 || r.Candidates != 1 || r.Missing != 1 {
		t.Fatalf("%+v %v", r, e)
	}
	if len(r.CandidateSamples) != 1 || r.CandidateSamples[0] == "orphan.png" {
		t.Fatal("unsafe sample")
	}
	f.registrations = []Registration{{1, "/late.png"}}
	f.exists = map[string]bool{"late.png": true}
	r, _, e = New(f, f, f).Run(context.Background(), now)
	if e != nil || r.Missing != 0 {
		t.Fatal("late committed upload reported missing", e)
	}
}
func TestPartialScanNeverPublishesSuccess(t *testing.T) {
	f := &fixture{fail: true}
	r, _, e := New(f, f, f).Run(context.Background(), time.Now())
	if e == nil || !r.CompletedAt.IsZero() {
		t.Fatal("partial scan published")
	}
	f.fail = false
	f.locked = true
	r, acquired, e := New(f, f, f).Run(context.Background(), time.Now())
	if e != nil || acquired || !r.CompletedAt.IsZero() {
		t.Fatal("non-owner ran audit")
	}
}
func TestInventoryBounds(t *testing.T) {
	f := &fixture{objects: make([]Object, PageSize+1)}
	if _, _, e := New(f, f, f).Run(context.Background(), time.Now()); e == nil {
		t.Fatal("unbounded inventory")
	}
}
