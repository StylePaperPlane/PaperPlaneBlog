package httpapi

import (
	"net/http"
	"paperplane/core2/internal/contracts"
	"paperplane/core2/internal/talks"
)

func (s *Server) talkList(w http.ResponseWriter, r *http.Request) {
	page, size, e := pageQuery(r, 100)
	if e != nil {
		s.fail(w, e)
		return
	}
	v, e := s.Talks.List(r.Context(), page, size)
	if e != nil {
		s.fail(w, e)
		return
	}
	respondPage(w, v, talkView)
}
func (s *Server) talkSave(update bool) http.HandlerFunc {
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
		v, e := decode[contracts.SaveTalkRequest](r)
		if e == nil {
			e = s.Talks.Save(r.Context(), id, talks.Save{TalkTitle: v.TalkTitle, Content: v.Content})
		}
		if e != nil {
			s.fail(w, e)
			return
		}
		respond(w, nil)
	}
}
func (s *Server) talkDelete(w http.ResponseWriter, r *http.Request) {
	id, e := pathID(r)
	if e == nil {
		e = s.Talks.Delete(r.Context(), id)
	}
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, nil)
}
