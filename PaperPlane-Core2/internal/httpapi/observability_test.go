package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"paperplane/core2/internal/config"
	"paperplane/core2/internal/contracts"
	"paperplane/core2/internal/identity"
	"paperplane/core2/internal/observe"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestRequestIdentityPanicDiagnosticsAndInternalMetrics(t *testing.T) {
	var logs bytes.Buffer
	metrics := observe.New()
	tokens := identity.NewTokens([]byte("diagnostic-unit-signing-key-random-32bytes"), time.Hour)
	serviceToken := "isolated-metrics-service-token-32bytes"
	handler := New(Dependencies{Config: config.Config{ServiceToken: serviceToken, MaxUploadBytes: 1024}, Tokens: tokens, Identity: identity.New(panicAccounts{}, nil, tokens), Metrics: metrics, Log: slog.New(slog.NewJSONHandler(&logs, nil))})
	request := httptest.NewRequest("GET", "/health?token=query-private", nil)
	request.Header.Set("X-Request-ID", "spoofed-private-id")
	request.Header.Set("Cookie", "session=cookie-private")
	request.Header.Set("Authorization", "Bearer private-input-token")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, request)
	id := w.Header().Get("X-Request-ID")
	if w.Code != 200 || !regexp.MustCompile(`^[a-f0-9]{32}$`).MatchString(id) {
		t.Fatal("missing server request ID", w.Code, id)
	}
	unknown := httptest.NewRequest("GET", "/private-personal-path?cookie=private", nil)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, unknown)
	if w.Code != 404 {
		t.Fatal(w.Code)
	}
	// An uninitialized business module deliberately panics after valid auth.
	request = httptest.NewRequest("GET", "/api/v2/admin/settings", nil)
	request.Header.Set("Authorization", "Bearer "+tokens.Issue(identity.Account{Username: identity.Digest("admin"), PasswordHash: "fixture"}))
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, request)
	var failure contracts.ErrorResponse
	_ = json.Unmarshal(w.Body.Bytes(), &failure)
	if w.Code != 500 || failure.RequestID == "" || failure.RequestID != w.Header().Get("X-Request-ID") {
		t.Fatal("panic not correlated", w.Code, w.Body.String())
	}
	for _, secret := range []string{"query-private", "cookie-private", "private-input-token", "spoofed-private-id", "private-personal-path"} {
		if strings.Contains(logs.String(), secret) {
			t.Fatal("sensitive request information logged", secret)
		}
	}
	if !strings.Contains(logs.String(), `"stack"`) || !strings.Contains(logs.String(), id) {
		t.Fatal("missing correlation/stack")
	}
	for _, token := range []string{"", "wrong", serviceToken} {
		request = httptest.NewRequest("GET", "/api/internal/metrics", nil)
		request.Header.Set("X-PaperPlane-Service-Token", token)
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, request)
		if token != serviceToken && w.Code != 401 {
			t.Fatal("metrics exposed", w.Code)
		}
		if token == serviceToken && (w.Code != 200 || !strings.Contains(w.Body.String(), "paperplane_http_request_duration_seconds")) {
			t.Fatal("metrics unavailable", w.Code)
		}
	}
}
func TestPanicAfterPartialResponseAbortsWithoutAppendingJSON(t *testing.T) {
	s := &Server{Dependencies: Dependencies{Metrics: observe.New(), Log: slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))}}
	handler := s.trace(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("partial"))
		panic("private panic payload")
	}))
	w := httptest.NewRecorder()
	defer func() {
		if recover() != http.ErrAbortHandler {
			t.Error("partially written response was not aborted")
		}
		if w.Body.String() != "partial" {
			t.Error("error JSON appended to partial payload")
		}
	}()
	handler.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
}

type panicAccounts struct{}

func (panicAccounts) FindAccount(context.Context, string) (identity.Account, error) {
	panic("private dependency panic")
}
