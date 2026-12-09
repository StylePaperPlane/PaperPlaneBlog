package httpapi

import (
	"net/http"
	"paperplane/core2/internal/contracts"
)

func (s *Server) profile(w http.ResponseWriter, r *http.Request) {
	v, e := s.Settings.Profile(r.Context())
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, contracts.Profile{UserAvatar: v.UserAvatar, BlogAuthor: v.BlogAuthor, BlogTitle: v.BlogTitle})
}
func (s *Server) social(w http.ResponseWriter, r *http.Request) {
	v, e := s.Settings.Social(r.Context())
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, socialView(v))
}
func (s *Server) settingsGet(w http.ResponseWriter, r *http.Request) {
	v, e := s.Settings.Get(r.Context())
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, settingsView(v))
}
func (s *Server) settingsUpdate(w http.ResponseWriter, r *http.Request) {
	v, e := decode[contracts.UpdateSettingsRequest](r)
	if e == nil {
		e = s.Settings.Update(r.Context(), settingsCommand(v))
	}
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, nil)
}
