package notes

import (
	"context"
	"errors"
	"paperplane/core2/internal/domain"
	"strings"
	"testing"
	"time"
)

type fakeRepository struct {
	query      Query
	public     bool
	written    *Note
	patch      *Patch
	writeCalls int
	err        error
}

func (r *fakeRepository) ListNotes(_ context.Context, q Query) (domain.Page[Summary], error) {
	r.query = q
	return domain.Page[Summary]{Items: []Summary{}}, r.err
}
func (r *fakeRepository) FindNote(_ context.Context, _ int64, public bool) (Note, error) {
	r.public = public
	return Note{}, r.err
}
func (r *fakeRepository) InsertNote(_ context.Context, v Note) error {
	r.written = &v
	r.writeCalls++
	return r.err
}
func (r *fakeRepository) PatchNote(_ context.Context, _ int64, v Patch) error {
	r.patch = &v
	r.writeCalls++
	return r.err
}
func (r *fakeRepository) DeleteNotes(context.Context, []int64) error { r.writeCalls++; return r.err }
func TestPublicVisibilityCannotBeSelectedByCaller(t *testing.T) {
	r := &fakeRepository{}
	s := New(r)
	ctx := context.Background()
	private := "private"
	q := Query{Public: false, Status: &private}
	if _, e := s.List(ctx, q, false); e != nil || !r.query.Public {
		t.Fatal("public scope lost", e)
	}
	if _, e := s.List(ctx, Query{Public: true}, true); e != nil || r.query.Public {
		t.Fatal("admin scope changed", e)
	}
	_, _ = s.Find(ctx, 1, false)
	if !r.public {
		t.Fatal("public detail can see draft")
	}
	_, _ = s.Find(ctx, 1, true)
	if r.public {
		t.Fatal("admin cannot inspect unpublished article")
	}
}
func TestCreateOwnsTimestampsAndPublicationRules(t *testing.T) {
	r := &fakeRepository{}
	s := New(r)
	now := domain.Timestamp{Time: time.Date(2026, 10, 18, 12, 34, 56, 0, domain.Location)}
	s.now = func() domain.Timestamp { return now }
	in := Create{NoteTitle: "  文章标题  ", NoteContent: "正文", NoteCategory: 1, NoteTags: "1,22"}
	if e := s.Create(context.Background(), in); e != nil {
		t.Fatal(e)
	}
	if r.written.NoteTitle != "文章标题" || r.written.Status != "public" || !r.written.CreateTime.Equal(now.Time) || !r.written.UpdateTime.Equal(now.Time) || !r.written.PublishTime.Equal(now.Time) {
		t.Fatal("server timestamps/publication defaults incorrect")
	}
	scheduled := domain.Timestamp{Time: now.Add(24 * time.Hour)}
	in.PublishTime = scheduled
	if e := s.Create(context.Background(), in); e != nil || !r.written.PublishTime.Equal(scheduled.Time) || !r.written.CreateTime.Equal(now.Time) {
		t.Fatal("publish timestamp overwrote create time", e)
	}
}
func TestInvalidArticleCommandsNeverReachPersistence(t *testing.T) {
	valid := Create{NoteTitle: "title", NoteContent: "body", NoteCategory: 1, Status: "public"}
	cases := []struct {
		name   string
		mutate func(*Create)
	}{
		{"empty title", func(v *Create) { v.NoteTitle = "  " }},
		{"database title limit", func(v *Create) { v.NoteTitle = strings.Repeat("字", 51) }},
		{"blank body", func(v *Create) { v.NoteContent = "" }},
		{"missing category", func(v *Create) { v.NoteCategory = 0 }},
		{"unknown state", func(v *Create) { v.Status = "deleted" }},
		{"invalid top flag", func(v *Create) { v.IsTop = 2 }},
		{"invalid tags", func(v *Create) { v.NoteTags = "1,abc" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := &fakeRepository{}
			v := valid
			tc.mutate(&v)
			if e := New(r).Create(context.Background(), v); e == nil || r.writeCalls != 0 {
				t.Fatal("invalid input persisted", e)
			}
		})
	}
}
func TestPatchOwnsUpdateTimeAndRejectsMeaninglessWrites(t *testing.T) {
	r := &fakeRepository{}
	s := New(r)
	ctx := context.Background()
	now := domain.Timestamp{Time: time.Date(2026, 10, 18, 12, 0, 0, 0, domain.Location)}
	s.now = func() domain.Timestamp { return now }
	forged := domain.Timestamp{Time: now.Add(-time.Hour)}
	if e := s.Update(ctx, 1, Patch{UpdateTime: &forged}); e == nil || r.writeCalls != 0 {
		t.Fatal("timestamp-only patch persisted")
	}
	title := "changed"
	if e := s.Update(ctx, 1, Patch{NoteTitle: &title, UpdateTime: &forged}); e != nil || !r.patch.UpdateTime.Equal(now.Time) {
		t.Fatal("client controlled update time", e)
	}
	if r.patch.PublishTime != nil || r.patch.NoteContent != nil {
		t.Fatal("patch overwrote absent fields")
	}
	zero := domain.Timestamp{}
	if e := s.Update(ctx, 1, Patch{PublishTime: &zero}); e == nil {
		t.Fatal("cleared required publish timestamp")
	}
	r.err = errors.New("persistence failed")
	if e := s.Update(ctx, 1, Patch{NoteTitle: &title}); !errors.Is(e, r.err) {
		t.Fatal("persistence failure suppressed")
	}
}
func TestQueryBoundsAndTimeOrdering(t *testing.T) {
	r := &fakeRepository{}
	s := New(r)
	ctx := context.Background()
	early := domain.Timestamp{Time: time.Now()}
	late := domain.Timestamp{Time: early.Add(time.Hour)}
	for _, q := range []Query{{PageSize: 101}, {Page: 100001}, {Tags: make([]int64, 101)}, {StartTime: &late, EndTime: &early}} {
		if _, e := s.List(ctx, q, false); e == nil {
			t.Fatal("invalid query allowed")
		}
	}
}

func TestEveryListCommandHasADatabaseLimit(t *testing.T) {
	r := &fakeRepository{}
	s := New(r)
	for _, q := range []Query{{}, {Top: new(int)}, {Title: "search"}} {
		if _, e := s.List(context.Background(), q, false); e != nil {
			t.Fatal(e)
		}
		if !r.query.Paged || r.query.PageSize != 100 || r.query.Page != 1 {
			t.Fatal("unbounded list", r.query)
		}
	}
	if _, e := s.List(context.Background(), Query{Paged: true}, false); e != nil || r.query.PageSize != 4 {
		t.Fatal("paged default changed", r.query, e)
	}
}
