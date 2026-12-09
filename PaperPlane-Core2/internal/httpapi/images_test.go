package httpapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"paperplane/core2/internal/filestore"
	"paperplane/core2/internal/images"
	"path/filepath"
	"testing"
)

func TestSVGDownloadRendersAsImageAndRetainsSecurityHeaders(t *testing.T) {
	root := t.TempDir()
	body := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10"/></svg>`
	if err := os.WriteFile(filepath.Join(root, "cover.svg"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := filestore.NewLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s := &Server{Dependencies: Dependencies{Images: images.New(nil, store, 1<<20)}}
	request := httptest.NewRequest("GET", "/uploads/cover.svg", nil)
	request.SetPathValue("filename", "cover.svg")
	response := httptest.NewRecorder()
	s.middleware(http.HandlerFunc(s.download)).ServeHTTP(response, request)
	if response.Code != 200 || response.Header().Get("Content-Type") != "image/svg+xml" || response.Body.String() != body {
		t.Fatalf("SVG response: status=%d type=%q bodyMatches=%t", response.Code, response.Header().Get("Content-Type"), response.Body.String() == body)
	}
	if response.Header().Get("X-Content-Type-Options") != "nosniff" || response.Header().Get("Content-Security-Policy") != "default-src 'none'; sandbox" {
		t.Fatal("SVG security headers were lost")
	}
}
