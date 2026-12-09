package friends

import (
	"context"
	"net/url"
	"paperplane/core2/internal/domain"
)

type Friend struct {
	FriendKey   int64
	Status      int
	SiteName    string
	Avatar      string
	SiteURL     string
	Description string
}
type Repository interface {
	ListFriends(context.Context) ([]Friend, error)
	InsertFriend(context.Context, Friend) error
	DeleteFriends(context.Context, []int64) error
}
type Service struct{ repo Repository }

func New(r Repository) *Service                             { return &Service{r} }
func (s *Service) List(c context.Context) ([]Friend, error) { return s.repo.ListFriends(c) }
func (s *Service) Create(c context.Context, v Friend) error {
	if e := domain.Text(v.SiteName, 20, "site name"); e != nil {
		return e
	}
	if len(v.Avatar) > 300 || len(v.SiteURL) > 50 || len([]rune(v.Description)) > 50 {
		return domain.Fail(domain.Invalid, "Friend fields exceed database limits")
	}
	u, e := url.Parse(v.SiteURL)
	if e != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return domain.Fail(domain.Invalid, "Invalid site URL")
	}
	if v.Status != 0 && v.Status != 1 {
		return domain.Fail(domain.Invalid, "Invalid friend status")
	}
	return s.repo.InsertFriend(c, v)
}
func (s *Service) Delete(c context.Context, ids []int64) error {
	if e := domain.IDs(ids); e != nil {
		return e
	}
	return s.repo.DeleteFriends(c, ids)
}
