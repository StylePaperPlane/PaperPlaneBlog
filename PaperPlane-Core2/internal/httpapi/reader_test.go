package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"paperplane/core2/internal/config"
	"paperplane/core2/internal/contracts"
	"paperplane/core2/internal/reader"
	"paperplane/core2/internal/testsupport"
)

type siteVerifier struct{}

func (siteVerifier) VerifySite(context.Context, string, string, string) error { return nil }
func TestPublicProtectionHTTPAndTrustedIdentity(t *testing.T) {
	p := reader.DefaultPolicy()
	p.ReaderBurst = 2
	p.IPBurst = 4
	state, _, _ := testsupport.ReaderState(t, p, []byte("http-reader-test-independent-random-32-bytes"))
	guard, e := reader.New(state, []byte("http-reader-test-independent-random-32-bytes"), p, siteVerifier{})
	if e != nil {
		t.Fatal(e)
	}
	defer guard.Close()
	s := &Server{Dependencies: Dependencies{Config: config.Config{Environment: "production", TrustedPeers: []netip.Addr{netip.MustParseAddr("172.30.98.2")}}, Reader: guard}}
	s.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	reads := 0
	handler := s.protect(func(w http.ResponseWriter, _ *http.Request) { reads++; respond(w, "content") })
	call := func(cookie *http.Cookie, peer, forwarded string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "https://blog.example/api/v2/profile", nil)
		req.RemoteAddr = peer
		req.Header.Set("X-Real-IP", forwarded)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler(w, req)
		return w
	}
	rejected := call(nil, "198.51.100.2:1234", "192.0.2.1")
	if rejected.Code != 401 || reads != 0 {
		t.Fatal("direct peer reached public data", rejected.Code)
	}
	first := call(nil, "172.30.98.2:1234", "192.0.2.1")
	if first.Code != 200 {
		t.Fatal(first.Code)
	}
	c := first.Result().Cookies()[0]
	if c.Name != "__Host-paperplane_reader" || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Domain != "" || c.Path != "/" {
		t.Fatal("unsafe identity cookie", c.Name)
	}
	if w := call(c, "172.30.98.2:1234", "192.0.2.1"); w.Code != 200 {
		t.Fatal(w.Code)
	}
	limited := call(c, "172.30.98.2:1234", "192.0.2.99")
	if limited.Code != 429 || limited.Header().Get("Retry-After") == "" || reads != 2 {
		t.Fatal("reader/IP change bypassed request limit", limited.Code)
	}
	var result reader.Decision
	if e = json.Unmarshal(limited.Body.Bytes(), &result); e != nil || result.Reason != "reader_rate_limited" {
		t.Fatal(result, e)
	}
	guard.Close()
	if w := call(c, "172.30.98.2:1234", "192.0.2.1"); w.Code != 503 {
		t.Fatal("store failure did not close access", w.Code)
	}
}
func TestCrossSiteAndMissingGuardNeverExposeRead(t *testing.T) {
	s := &Server{Dependencies: Dependencies{Log: slog.New(slog.NewTextHandler(io.Discard, nil))}}
	handler := s.protect(func(http.ResponseWriter, *http.Request) { t.Error("unguarded data read") })
	req := httptest.NewRequest("GET", "/api/v2/notes", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	handler(w, req)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	req.Header.Del("Sec-Fetch-Site")
	w = httptest.NewRecorder()
	handler(w, req)
	if w.Code != 503 || !strings.Contains(w.Body.String(), "reader_protection_unavailable") {
		t.Fatal(w.Code)
	}
}

func TestChallengeHTTPRecoveryReplayAndPersistentQuota(t *testing.T) {
	p := reader.DefaultPolicy()
	p.ReaderArticles = 1
	p.VerifiedArticles = 2
	state, _, _ := testsupport.ReaderState(t, p, []byte("http-reader-recovery-independent-random-32bytes"))
	guard, e := reader.New(state, []byte("http-reader-recovery-independent-random-32bytes"), p, siteVerifier{})
	if e != nil {
		t.Fatal(e)
	}
	defer guard.Close()
	s := &Server{Dependencies: Dependencies{Config: config.Config{Environment: "development", MaxUploadBytes: 4096}, Reader: guard, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v2/notes/{id}", s.protect(func(w http.ResponseWriter, _ *http.Request) { respond(w, "article") }))
	mux.HandleFunc("POST /api/v2/site-access/challenge", s.siteAccess(false))
	mux.HandleFunc("POST /api/v2/site-access/verify", s.siteAccess(true))
	handler := s.middleware(mux)
	var cookie *http.Cookie
	call := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr = "192.0.2.1:1234"
		r.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if cookies := w.Result().Cookies(); len(cookies) > 0 {
			cookie = cookies[0]
		}
		return w
	}
	if w := call("GET", "/api/v2/notes/1", ""); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := call("GET", "/api/v2/notes/2", ""); w.Code != 403 {
		t.Fatal(w.Code)
	}
	w := call("POST", "/api/v2/site-access/challenge", "{}")
	var result struct{ Data contracts.AccessChallenge }
	if e = json.Unmarshal(w.Body.Bytes(), &result); e != nil || w.Code != 200 || result.Data.ChallengeID == "" {
		t.Fatal(w.Code, e)
	}
	if w = call("POST", "/api/v2/site-access/verify", `{"challengeId":"forged","token":"token"}`); w.Code != 403 {
		t.Fatal("forged challenge accepted", w.Code)
	}
	body := fmt.Sprintf(`{"challengeId":%q,"token":"token"}`, result.Data.ChallengeID)
	if w = call("POST", "/api/v2/site-access/verify", body); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w = call("POST", "/api/v2/site-access/verify", body); w.Code != 403 {
		t.Fatal("challenge replay accepted", w.Code)
	}
	if w = call("GET", "/api/v2/notes/2", ""); w.Code != 200 {
		t.Fatal("verified read failed", w.Code)
	}
	if w = call("GET", "/api/v2/notes/3", ""); w.Code != 429 || !strings.Contains(w.Body.String(), "article_budget_exhausted") {
		t.Fatal("verification reset quota", w.Code, w.Body.String())
	}
}
