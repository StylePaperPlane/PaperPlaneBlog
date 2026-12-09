package httpapi

import (
	"net/http/httptest"
	"net/netip"
	"paperplane/core2/internal/config"
	"testing"
)

func TestCanonicalIPRequiresTrustedConnection(t *testing.T) {
	s := &Server{Dependencies: Dependencies{Config: config.Config{Environment: "production", TrustedPeers: []netip.Addr{netip.MustParseAddr("172.30.98.2")}}}}
	r := httptest.NewRequest("POST", "/api/v2/sessions", nil)
	r.Header.Set("X-Real-IP", "203.0.113.1")
	r.RemoteAddr = "198.51.100.2:1234"
	if _, e := s.clientIP(r); e == nil {
		t.Fatal("forged proxy trusted")
	}
	r.RemoteAddr = "172.30.98.2:1234"
	if ip, e := s.clientIP(r); e != nil || ip != "203.0.113.1" {
		t.Fatal("canonical IP lost")
	}
	s.Config.Environment = "development"
	if ip, e := s.clientIP(r); e != nil || ip != "172.30.98.2" {
		t.Fatal("development trusted client header")
	}
}
