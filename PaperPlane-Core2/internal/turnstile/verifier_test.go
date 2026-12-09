package turnstile

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"paperplane/core2/internal/domain"
	"testing"
)

func TestVerificationFactsAndAvailability(t *testing.T) {
	cases := []struct {
		name, body string
		status     int
		kind       domain.Kind
	}{
		{"accepted", `{"success":true,"hostname":"blog.example","action":"admin_login"}`, 200, ""},
		{"wrong action", `{"success":true,"hostname":"blog.example","action":"media_playback"}`, 200, domain.Unauthorized},
		{"wrong hostname", `{"success":true,"hostname":"evil.example","action":"admin_login"}`, 200, domain.Unauthorized},
		{"replayed token", `{"success":false,"error-codes":["timeout-or-duplicate"]}`, 200, domain.Unauthorized},
		{"outage", `unavailable`, 503, domain.Unavailable},
		{"bad secret", `{"success":false,"error-codes":["invalid-input-secret"]}`, 200, domain.Unavailable}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = r.ParseForm()
				if r.Form.Get("secret") != "test-secret" || r.Form.Get("response") != "token" {
					t.Error("verification request malformed")
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			v := NewEndpoint("test-secret", "blog.example", server.URL, server.Client())
			err := v.Verify(context.Background(), "token", "127.0.0.1")
			if tc.kind == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else {
				var de *domain.Error
				if !errors.As(err, &de) || de.Kind != tc.kind {
					t.Fatalf("unexpected rejection %v", err)
				}
			}
		})
	}
}

func TestSiteVerificationBindsActionHostnameAndChallenge(t *testing.T) {
	for _, tc := range []struct {
		name, action, host, nonce string
		accepted                  bool
	}{
		{"accepted", "site_access", "blog.example", "challenge-a", true},
		{"login token rejected", "admin_login", "blog.example", "challenge-a", false},
		{"different challenge", "site_access", "blog.example", "challenge-b", false},
		{"missing binding", "site_access", "blog.example", "", false},
		{"other hostname", "site_access", "evil.example", "challenge-a", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprintf(w, `{"success":true,"action":%q,"hostname":%q,"cdata":%q}`, tc.action, tc.host, tc.nonce)
			}))
			defer server.Close()
			e := NewEndpoint("secret", "blog.example", server.URL, server.Client()).VerifySite(context.Background(), "token", "192.0.2.1", "challenge-a")
			if (e == nil) != tc.accepted {
				t.Fatal("unexpected verification result", e)
			}
		})
	}
}
