package filestore

import (
	"strings"
	"testing"
)

func TestContentTypeRecognizesSVGWithoutTrustingAnExtension(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"svg", `<svg xmlns="http://www.w3.org/2000/svg"/>`, "image/svg+xml"},
		{"xml declaration", `<?xml version="1.0"?><!-- cover --><svg xmlns="http://www.w3.org/2000/svg"/>`, "image/svg+xml"},
		{"utf8 bom", "\xef\xbb\xbf<svg xmlns=\"http://www.w3.org/2000/svg\"/>", "image/svg+xml"},
		{"long comment", `<!--` + strings.Repeat("x", 1024) + `--><svg xmlns="http://www.w3.org/2000/svg"/>`, "image/svg+xml"},
		{"wrong root", `<html><svg xmlns="http://www.w3.org/2000/svg"/></html>`, "text/html; charset=utf-8"},
		{"wrong namespace", `<svg xmlns="https://example.invalid"/>`, "text/plain; charset=utf-8"},
		{"truncated root", `<svg xmlns="http://www.w3.org/2000/svg"`, "text/plain; charset=utf-8"},
		{"plain text", "not an image", "text/plain; charset=utf-8"},
		{"png", "\x89PNG\r\n\x1a\n", "image/png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := contentType([]byte(tc.body)); got != tc.want {
				t.Fatalf("Content-Type = %q, want %q", got, tc.want)
			}
		})
	}
}
