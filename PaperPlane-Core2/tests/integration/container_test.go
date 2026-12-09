package integration

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"paperplane/core2/internal/identity"
	"paperplane/core2/internal/postgres"
	"strings"
	"testing"
	"time"
)

// This test targets only an explicitly started LOCAL release container, never production.
func TestReleaseContainer(t *testing.T) {
	origin := os.Getenv("CORE2_TEST_RELEASE_ORIGIN")
	if origin == "" {
		t.Skip("release container smoke test not requested")
	}
	u, e := url.Parse(origin)
	if e != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" {
		t.Fatal("release smoke refuses non-loopback origin")
	}
	key, e := base64.StdEncoding.DecodeString(os.Getenv("CORE2_TEST_RELEASE_KEY"))
	if e != nil || len(key) != 32 {
		t.Fatal("isolated release key missing")
	}
	repo, e := postgres.Open(context.Background(), testDSN(t), 2)
	if e != nil {
		t.Fatal(e)
	}
	defer repo.Close()
	token := adminToken(t, repo, identity.NewTokens(key, time.Hour))
	c := newClient(t, origin, token)
	c.call("GET", "/health", nil, false, 200)
	c.call("GET", "/api/v2/categories", nil, false, 200)
	c.call("GET", "/api/v2/admin/settings", nil, true, 200)
	serviceToken := os.Getenv("CORE2_TEST_RELEASE_SERVICE_TOKEN")
	if len(serviceToken) < 32 {
		t.Fatal("isolated service token required")
	}
	for _, credential := range []string{"", serviceToken} {
		req, _ := http.NewRequest("GET", origin+"/api/internal/metrics", nil)
		req.Header.Set("X-PaperPlane-Service-Token", credential)
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if credential == "" && resp.StatusCode != 401 {
			t.Fatal("internal metrics exposed")
		}
		if credential != "" && (resp.StatusCode != 200 || !strings.Contains(string(data), "paperplane_db_connections_total") || !strings.Contains(string(data), "paperplane_http_request_duration_seconds")) {
			t.Fatal("runtime pool/request metrics unavailable", resp.StatusCode)
		}
	}
	png, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aU1cAAAAASUVORK5CYII=")
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, _ := form.CreateFormFile("file", "large.png")
	_, _ = part.Write(png)
	_, _ = io.CopyN(part, strings.NewReader(strings.Repeat("x", 9<<20)), 9<<20)
	_ = form.WriteField("folderName", "release-smoke")
	_ = form.Close()
	req, _ := http.NewRequest("POST", origin+"/api/v2/admin/images", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	resp, e := http.DefaultClient.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("large multipart in scratch runtime failed: %d %s", resp.StatusCode, data)
	}
	var result struct{ Data string }
	result = decoded[struct{ Data string }](t, data)
	c.call("DELETE", "/api/v2/admin/images", []string{result.Data}, true, 200)
}
