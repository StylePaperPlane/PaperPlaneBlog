package httpapi

import (
	"crypto/subtle"
	"net/http"
	"net/netip"
	"paperplane/core2/internal/domain"
)

func (s *Server) authorize(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			s.fail(w, domain.Fail(domain.Unauthorized, "Authentication required"))
			return
		}
		if s.Identity == nil {
			s.fail(w, domain.Fail(domain.Unavailable, "Identity verification unavailable"))
			return
		}
		if e := s.Identity.Authorize(r.Context(), r.Header.Get("Authorization")); e != nil {
			s.fail(w, e)
			return
		}
		next(w, r)
	})
}
func (s *Server) clientIP(r *http.Request) (string, error) {
	peer, e := netip.ParseAddrPort(r.RemoteAddr)
	if e != nil {
		return "", domain.Fail(domain.Invalid, "Invalid connection peer")
	}
	ip := peer.Addr().Unmap()
	if s.Config.Environment != "production" {
		return ip.String(), nil
	}
	trusted := false
	for _, p := range s.Config.TrustedPeers {
		if p == ip {
			trusted = true
		}
	}
	if !trusted {
		return "", domain.Fail(domain.Unauthorized, "Untrusted proxy peer")
	}
	client, e := netip.ParseAddr(r.Header.Get("X-Real-IP"))
	if e != nil {
		return "", domain.Fail(domain.Invalid, "Missing canonical client IP")
	}
	return client.Unmap().String(), nil
}
func (s *Server) introspect(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if len(s.Config.ServiceToken) < 32 || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-PaperPlane-Service-Token")), []byte(s.Config.ServiceToken)) != 1 {
		w.WriteHeader(401)
		return
	}
	if s.Identity == nil {
		s.fail(w, domain.Fail(domain.Unavailable, "Identity verification unavailable"))
		return
	}
	if e := s.Identity.Authorize(r.Context(), r.Header.Get("Authorization")); e != nil {
		s.fail(w, e)
		return
	}
	w.WriteHeader(204)
}
func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		// Nginx enforces the same bound. Multipart parsing additionally limits memory.
		r.Body = http.MaxBytesReader(w, r.Body, s.Config.MaxUploadBytes+(1<<20))
		next.ServeHTTP(w, r)
	})
}
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if s.Ping != nil {
		if e := s.Ping(r.Context()); e != nil {
			s.fail(w, domain.Wrap(domain.Unavailable, "Dependency unavailable", e))
			return
		}
	}
	respond(w, map[string]string{"status": "ok"})
}
