package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"paperplane/core2/internal/contracts"
	"paperplane/core2/internal/domain"
	"paperplane/core2/internal/observe"
	"paperplane/core2/internal/reader"
)

func (s *Server) readerIdentity(w http.ResponseWriter, r *http.Request) (id, ip string, ok bool) {
	if s.Reader == nil {
		s.readerUnavailable(w)
		return
	}
	ip, e := s.clientIP(r)
	if e != nil {
		s.fail(w, e)
		return
	}
	name := "paperplane_reader"
	secure := s.Config.Environment == "production"
	if secure {
		name = "__Host-paperplane_reader"
	}
	raw := ""
	if c, e := r.Cookie(name); e == nil {
		raw = c.Value
	}
	id, replacement, e := s.Reader.Identity(r.Context(), raw)
	if e != nil {
		s.readerUnavailable(w)
		return
	}
	if replacement != "" {
		http.SetCookie(w, &http.Cookie{Name: name, Value: replacement, Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode, MaxAge: 86400, Expires: time.Now().Add(24 * time.Hour)})
	}
	return id, ip, true
}
func (s *Server) readerUnavailable(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "5")
	s.readerResponse(w, http.StatusServiceUnavailable, reader.Decision{Reason: "reader_protection_unavailable", RetryAfter: 5})
}
func (s *Server) readerResponse(w http.ResponseWriter, status int, d reader.Decision) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if d.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(d.RetryAfter))
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(contracts.ProtectionResponse{Code: status, Reason: d.Reason, RetryAfter: d.RetryAfter, VerificationRequired: d.VerificationRequired})
	if s.Metrics != nil {
		s.Metrics.Denial(d.Reason)
	}
	s.Log.Info("reader request denied", append(requestFields(w), "reason", d.Reason, "status", status)...)
}
func (s *Server) readerDecision(w http.ResponseWriter, d reader.Decision, e error) bool {
	if e != nil {
		var problem *domain.Error
		if errors.As(e, &problem) && (problem.Kind == domain.Unauthorized || problem.Kind == domain.Invalid) {
			s.readerResponse(w, 403, reader.Decision{Reason: "verification_rejected", VerificationRequired: true})
			return false
		}
		s.Log.Warn("reader operation failed", append(requestFields(w), observe.ErrorFields(e)...)...)
		if s.Metrics != nil {
			if errors.Is(e, reader.ErrUnavailable) {
				s.Metrics.DependencyFailure("reader_store")
			} else {
				s.Metrics.DependencyFailure("turnstile")
			}
		}
		s.readerUnavailable(w)
		return false
	}
	if !d.Allowed() {
		status := 429
		if d.VerificationRequired {
			status = 403
		}
		s.readerResponse(w, status, d)
		return false
	}
	return true
}
func (s *Server) protect(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), reader.RequestTimeout)
		defer cancel()
		r = r.WithContext(ctx)
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(reader.RequestTimeout))

		// Reject cross-site browser initiation. Headers are additional signals, not
		// identity: scripts can forge them and still face persistent quotas.
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			s.readerResponse(w, 403, reader.Decision{Reason: "cross_site_read_denied"})
			return
		}
		id, ip, ok := s.readerIdentity(w, r)
		if !ok {
			return
		}
		article := ""
		if r.PathValue("id") != "" && strings.HasPrefix(r.URL.Path, "/api/v2/notes/") {
			key, e := pathID(r)
			if e != nil {
				s.fail(w, e)
				return
			}
			article = strconv.FormatInt(key, 10)
		}
		release, d, e := s.Reader.Enter(r.Context(), id, ip, article)
		if !s.readerDecision(w, d, e) {
			return
		}
		defer func() {
			if e := release(); e != nil {
				s.Log.Warn("reader permit release failed", append(requestFields(w), observe.ErrorFields(e)...)...)
				if s.Metrics != nil {
					s.Metrics.DependencyFailure("reader_store")
				}
			}
		}()
		next(w, r)
	}
}
func (s *Server) siteAccess(verify bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), reader.RequestTimeout)
		defer cancel()
		r = r.WithContext(ctx)
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(reader.RequestTimeout))

		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			s.readerResponse(w, 403, reader.Decision{Reason: "cross_site_read_denied"})
			return
		}
		// Both endpoints require JSON: cross-site simple forms cannot mutate access.
		if strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" {
			s.fail(w, domain.Fail(domain.Invalid, "JSON required"))
			return
		}
		id, ip, ok := s.readerIdentity(w, r)
		if !ok {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if verify {
			input, e := decode[contracts.VerifyAccessRequest](r)
			if e != nil {
				s.fail(w, e)
				return
			}
			d, e := s.Reader.Verify(r.Context(), id, ip, input.ChallengeID, input.Token)
			if !s.readerDecision(w, d, e) {
				return
			}
			respond(w, contracts.VerifiedAccess{Verified: true})
			return
		}
		if _, e := decode[contracts.ChallengeRequest](r); e != nil {
			s.fail(w, e)
			return
		}
		c, d, e := s.Reader.Challenge(r.Context(), id, ip)
		if !s.readerDecision(w, d, e) {
			return
		}
		respond(w, contracts.AccessChallenge{ChallengeID: c.ID, ExpiresAt: c.ExpiresAt})
	}
}
