package notes

import (
	"context"
	"paperplane/core2/internal/domain"
	"strconv"
	"strings"
)

type Repository interface {
	ListNotes(context.Context, Query) (domain.Page[Summary], error)
	FindNote(context.Context, int64, bool) (Note, error)
	InsertNote(context.Context, Note) error
	PatchNote(context.Context, int64, Patch) error
	DeleteNotes(context.Context, []int64) error
}
type Service struct {
	repo Repository
	now  func() domain.Timestamp
}

func New(repo Repository) *Service { return &Service{repo, domain.Now} }
func (s *Service) List(ctx context.Context, q Query, admin bool) (domain.Page[Summary], error) {
	q.Public = !admin
	defaultSize := 100
	if q.Paged {
		defaultSize = 4
	}
	var e error
	q.Page, q.PageSize, e = domain.PageBounds(q.Page, q.PageSize, defaultSize)
	if e != nil {
		return domain.Page[Summary]{}, e
	}
	if len(q.Tags) > 100 {
		return domain.Page[Summary]{}, domain.Fail(domain.Invalid, "Too many tags")
	}
	if q.Top != nil && *q.Top != -1 && *q.Top != 0 && *q.Top != 1 {
		return domain.Page[Summary]{}, domain.Fail(domain.Invalid, "Invalid top filter")
	}
	if q.StartTime != nil && q.EndTime != nil && q.StartTime.After(q.EndTime.Time) {
		return domain.Page[Summary]{}, domain.Fail(domain.Invalid, "Invalid time range")
	}
	if q.Status != nil && !validStatus(*q.Status) {
		return domain.Page[Summary]{}, domain.Fail(domain.Invalid, "Invalid status")
	}
	if len(q.Title) > 200 {
		return domain.Page[Summary]{}, domain.Fail(domain.Invalid, "Search title too long")
	}
	q.Paged = true
	return s.repo.ListNotes(ctx, q)
}
func (s *Service) Find(ctx context.Context, id int64, admin bool) (Note, error) {
	if e := domain.ID(id); e != nil {
		return Note{}, e
	}
	return s.repo.FindNote(ctx, id, !admin)
}
func validStatus(v string) bool { return v == "public" || v == "private" || v == "draft" }
func tags(v string) error {
	if len(v) > 50 {
		return domain.Fail(domain.Invalid, "Tags exceed database field size")
	}
	if v != "" {
		for _, x := range strings.Split(v, ",") {
			n, e := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
			if e != nil || n <= 0 {
				return domain.Fail(domain.Invalid, "Invalid tag list")
			}
		}
	}
	return nil
}
func (s *Service) Create(ctx context.Context, input Create) error {
	n := Note{Summary: Summary{NoteTitle: input.NoteTitle, Description: input.Description, Cover: input.Cover, NoteCategory: input.NoteCategory, NoteTags: input.NoteTags, IsTop: input.IsTop, Status: input.Status, PublishTime: input.PublishTime}, NoteContent: input.NoteContent}
	n.NoteTitle = strings.TrimSpace(n.NoteTitle)
	if e := domain.Text(n.NoteTitle, 50, "title"); e != nil {
		return e
	}
	if e := domain.Text(n.NoteContent, 2_000_000, "content"); e != nil {
		return e
	}
	if len(n.Cover) > 300 || n.NoteCategory <= 0 {
		return domain.Fail(domain.Invalid, "Invalid cover/category")
	}
	if n.Status == "" {
		n.Status = "public"
	}
	if !validStatus(n.Status) || (n.IsTop != 0 && n.IsTop != 1) {
		return domain.Fail(domain.Invalid, "Invalid publication state")
	}
	if e := tags(n.NoteTags); e != nil {
		return e
	}
	now := s.now()
	n.CreateTime = now
	if n.PublishTime.IsZero() {
		n.PublishTime = n.CreateTime
	}
	n.UpdateTime = now
	return s.repo.InsertNote(ctx, n)
}
func (s *Service) Update(ctx context.Context, id int64, p Patch) error {
	if p.NoteTitle == nil && p.NoteContent == nil && p.Description == nil && p.Cover == nil && p.NoteCategory == nil && p.NoteTags == nil && p.IsTop == nil && p.Status == nil && p.PublishTime == nil {
		return domain.Fail(domain.Invalid, "No article fields to update")
	}
	if e := domain.ID(id); e != nil {
		return e
	}
	if p.NoteTitle != nil {
		*p.NoteTitle = strings.TrimSpace(*p.NoteTitle)
		if e := domain.Text(*p.NoteTitle, 50, "title"); e != nil {
			return e
		}
	}
	if p.NoteContent != nil {
		if e := domain.Text(*p.NoteContent, 2_000_000, "content"); e != nil {
			return e
		}
	}
	if p.Status != nil && !validStatus(*p.Status) {
		return domain.Fail(domain.Invalid, "Invalid status")
	}
	if p.IsTop != nil && *p.IsTop != 0 && *p.IsTop != 1 {
		return domain.Fail(domain.Invalid, "Invalid top state")
	}
	if p.NoteCategory != nil && *p.NoteCategory <= 0 {
		return domain.Fail(domain.Invalid, "Invalid category")
	}
	if p.Cover != nil && len(*p.Cover) > 300 {
		return domain.Fail(domain.Invalid, "Cover URL too long")
	}
	if p.NoteTags != nil {
		if e := tags(*p.NoteTags); e != nil {
			return e
		}
	}
	if p.PublishTime != nil && p.PublishTime.IsZero() {
		return domain.Fail(domain.Invalid, "Publication time cannot be null")
	}
	now := s.now()
	p.UpdateTime = &now
	return s.repo.PatchNote(ctx, id, p)
}
func (s *Service) Delete(ctx context.Context, ids []int64) error {
	if e := domain.IDs(ids); e != nil {
		return e
	}
	return s.repo.DeleteNotes(ctx, ids)
}
