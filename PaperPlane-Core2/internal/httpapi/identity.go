package httpapi

import (
	"net/http"
	"paperplane/core2/internal/contracts"
	"paperplane/core2/internal/domain"
	"paperplane/core2/internal/identity"
)

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	select {
	case s.loginSlots <- struct{}{}:
		defer func() { <-s.loginSlots }()
	default:
		s.fail(w, domain.Fail(domain.Unavailable, "Login verification is busy; retry later"))
		return
	}
	ip, e := s.clientIP(r)
	if e != nil {
		s.fail(w, e)
		return
	}
	v, e := decode[contracts.LoginRequest](r)
	if e != nil {
		s.fail(w, e)
		return
	}
	token, e := s.Identity.Login(r.Context(), identity.Credentials{Username: v.Username, Password: v.Password, TurnstileToken: v.TurnstileToken}, ip)
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, token)
}
