package httpapi

import (
	"net/http"
	"paperplane/core2/internal/contracts"
)

func (s *Server) friendList(w http.ResponseWriter, r *http.Request) {
	v, e := s.Friends.List(r.Context())
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, mapList(v, friendView))
}
func (s *Server) friendCreate(w http.ResponseWriter, r *http.Request) {
	v, e := decode[contracts.CreateFriendRequest](r)
	if e == nil {
		e = s.Friends.Create(r.Context(), friendCommand(v))
	}
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, nil)
}
func (s *Server) friendDelete(w http.ResponseWriter, r *http.Request) {
	v, e := decode[[]int64](r)
	if e == nil {
		e = s.Friends.Delete(r.Context(), v)
	}
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, nil)
}
