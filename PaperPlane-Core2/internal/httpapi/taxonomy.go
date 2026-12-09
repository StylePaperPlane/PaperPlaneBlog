package httpapi

import (
	"net/http"
	"paperplane/core2/internal/contracts"
	"paperplane/core2/internal/taxonomy"
)

func (s *Server) categoryList(w http.ResponseWriter, r *http.Request) {
	v, e := s.Taxonomy.Categories(r.Context())
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, mapList(v, categoryView))
}
func (s *Server) categorySave(update bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var id int64
		var e error
		if update {
			id, e = pathID(r)
			if e != nil {
				s.fail(w, e)
				return
			}
		}
		v, e := decode[contracts.SaveCategoryRequest](r)
		if e == nil {
			e = s.Taxonomy.SaveCategory(r.Context(), id, categoryCommand(v))
		}
		if e != nil {
			s.fail(w, e)
			return
		}
		respond(w, nil)
	}
}
func (s *Server) categoryDelete(w http.ResponseWriter, r *http.Request) {
	v, e := decode[[]int64](r)
	if e == nil {
		e = s.Taxonomy.DeleteCategories(r.Context(), v)
	}
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, nil)
}
func (s *Server) tagList(w http.ResponseWriter, r *http.Request) {
	l, e := level(r)
	if e != nil {
		s.fail(w, e)
		return
	}
	v, e := s.Taxonomy.Tags(r.Context(), l)
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, mapList(v, tagView))
}
func (s *Server) tagCreate(w http.ResponseWriter, r *http.Request) {
	l, e := level(r)
	if e != nil {
		s.fail(w, e)
		return
	}
	v, e := decode[contracts.CreateTagRequest](r)
	if e == nil {
		var command taxonomy.Tag
		command, e = tagCommand(v, l)
		if e == nil {
			e = s.Taxonomy.CreateTag(r.Context(), l, command)
		}
	}
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, nil)
}
func (s *Server) tagDelete(w http.ResponseWriter, r *http.Request) {
	v, e := decode[contracts.DeleteTagsRequest](r)
	if e == nil {
		e = s.Taxonomy.DeleteTags(r.Context(), taxonomy.DeleteTags{LevelOne: v.LevelOne, LevelTwo: v.LevelTwo})
	}
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, nil)
}
