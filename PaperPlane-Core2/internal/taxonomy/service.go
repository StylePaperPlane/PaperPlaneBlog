package taxonomy

import (
	"context"
	"paperplane/core2/internal/domain"
	"regexp"
	"strings"
)

type Repository interface {
	ListCategories(context.Context) ([]Category, error)
	SaveCategory(context.Context, int64, Category) error
	DeleteCategories(context.Context, []int64) error
	ListTags(context.Context, int) ([]Tag, error)
	InsertTag(context.Context, int, Tag) error
	DeleteTags(context.Context, DeleteTags) error
}
type Service struct{ repo Repository }

func New(r Repository) *Service { return &Service{r} }

var color = regexp.MustCompile(`^#(?:[a-fA-F0-9]{3}|[a-fA-F0-9]{6})$`)

func (s *Service) Categories(c context.Context) ([]Category, error) { return s.repo.ListCategories(c) }
func (s *Service) SaveCategory(c context.Context, id int64, v Category) error {
	if id < 0 {
		return domain.Fail(domain.Invalid, "Invalid category ID")
	}
	v.CategoryTitle = strings.TrimSpace(v.CategoryTitle)
	if e := domain.Text(v.CategoryTitle, 10, "category title"); e != nil {
		return e
	}
	if len([]rune(v.Introduce)) > 100 || len(v.Icon) > 300 {
		return domain.Fail(domain.Invalid, "Invalid category details")
	}
	if v.Color == "" {
		v.Color = "#000000"
	}
	if !color.MatchString(v.Color) {
		return domain.Fail(domain.Invalid, "Invalid color")
	}
	if v.PathName == "" {
		v.PathName = strings.Join(strings.Fields(v.CategoryTitle), "-")
	}
	if e := domain.Text(v.PathName, 20, "category path"); e != nil {
		return e
	}
	return s.repo.SaveCategory(c, id, v)
}
func (s *Service) DeleteCategories(c context.Context, ids []int64) error {
	if e := domain.IDs(ids); e != nil {
		return e
	}
	return s.repo.DeleteCategories(c, ids)
}
func (s *Service) Tags(c context.Context, level int) ([]Tag, error) {
	if level != 1 && level != 2 {
		return nil, domain.Fail(domain.Invalid, "Invalid tag level")
	}
	return s.repo.ListTags(c, level)
}
func (s *Service) CreateTag(c context.Context, level int, v Tag) error {
	if level != 1 && level != 2 {
		return domain.Fail(domain.Invalid, "Invalid tag level")
	}
	v.Title = strings.TrimSpace(v.Title)
	if e := domain.Text(v.Title, 20, "tag title"); e != nil {
		return e
	}
	if v.Color == "" {
		v.Color = "#ffffff"
	}
	if !color.MatchString(v.Color) {
		return domain.Fail(domain.Invalid, "Invalid color")
	}
	if level == 2 {
		if e := domain.ID(v.TagKey); e != nil {
			return e
		}
		if e := domain.Text(v.FatherTag, 20, "parent tag"); e != nil {
			return e
		}
	}
	return s.repo.InsertTag(c, level, v)
}
func (s *Service) DeleteTags(c context.Context, v DeleteTags) error {
	if len(v.LevelOne)+len(v.LevelTwo) == 0 {
		return domain.Fail(domain.Invalid, "Select tags")
	}
	for _, ids := range [][]int64{v.LevelOne, v.LevelTwo} {
		if len(ids) > 0 {
			if e := domain.IDs(ids); e != nil {
				return e
			}
		}
	}
	return s.repo.DeleteTags(c, v)
}
