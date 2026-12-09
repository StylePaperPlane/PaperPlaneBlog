package talks

import (
	"context"
	"paperplane/core2/internal/domain"
	"strings"
)

type Talk struct {
	TalkKey    int64
	TalkTitle  string
	Content    string
	CreateTime domain.Timestamp
	UpdateTime domain.Timestamp
}
type Save struct{ TalkTitle, Content string }

type Repository interface {
	ListTalks(context.Context, int, int) (domain.Page[Talk], error)
	SaveTalk(context.Context, int64, Talk) error
	DeleteTalk(context.Context, int64) error
}
type Service struct {
	repo Repository
	now  func() domain.Timestamp
}

func New(r Repository) *Service { return &Service{repo: r, now: domain.Now} }
func (s *Service) List(c context.Context, page, size int) (domain.Page[Talk], error) {
	page, size, e := domain.PageBounds(page, size, 100)
	if e != nil {
		return domain.Page[Talk]{}, e
	}
	return s.repo.ListTalks(c, page, size)
}
func (s *Service) Save(c context.Context, id int64, input Save) error {
	v := Talk{TalkTitle: input.TalkTitle, Content: input.Content}
	if id < 0 {
		return domain.Fail(domain.Invalid, "Invalid talk ID")
	}
	v.TalkTitle = strings.TrimSpace(v.TalkTitle)
	if e := domain.Text(v.TalkTitle, 50, "title"); e != nil {
		return e
	}
	if e := domain.Text(v.Content, 2_000_000, "content"); e != nil {
		return e
	}
	v.CreateTime = s.now()
	v.UpdateTime = v.CreateTime
	return s.repo.SaveTalk(c, id, v)
}
func (s *Service) Delete(c context.Context, id int64) error {
	if e := domain.ID(id); e != nil {
		return e
	}
	return s.repo.DeleteTalk(c, id)
}
