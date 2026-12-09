package filestore

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalFilesStayInsideRootAndCompensateShortUploads(t *testing.T) {
	root := t.TempDir()
	s, e := NewLocal(root)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	if e = s.Put(ctx, "image.png", strings.NewReader("png data"), 8, "image/png"); e != nil {
		t.Fatal(e)
	}
	f, e := s.Open(ctx, "image.png")
	if e != nil {
		t.Fatal(e)
	}
	b, _ := io.ReadAll(f.Body)
	f.Body.Close()
	if string(b) != "png data" {
		t.Fatal("bad file content")
	}
	for _, path := range []string{"../secret", "..\\secret", "/etc/passwd", ".hidden", "a/b"} {
		if _, e = s.Open(ctx, path); e == nil {
			t.Errorf("accepted %s", path)
		}
	}
	if e = s.Put(ctx, "short.png", strings.NewReader("short"), 10, "image/png"); e == nil {
		t.Fatal("short upload accepted")
	}
	if _, e = os.Stat(filepath.Join(root, "short.png")); !os.IsNotExist(e) {
		t.Fatal("failed upload retained")
	}
	outside := filepath.Join(t.TempDir(), "secret")
	_ = os.WriteFile(outside, []byte("private"), 0600)
	if e = os.Symlink(outside, filepath.Join(root, "escape.png")); e == nil {
		if f, e = s.Open(ctx, "escape.png"); e == nil {
			f.Body.Close()
			t.Fatal("symlink escaped root")
		}
	}
}

func TestLocalSVGHasAnImageContentType(t *testing.T) {
	root := t.TempDir()
	data := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="blue"/></svg>`
	if err := os.WriteFile(filepath.Join(root, "cover.svg"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := NewLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	file, err := store.Open(context.Background(), "cover.svg")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Body.Close()
	if file.ContentType != "image/svg+xml" {
		t.Fatalf("SVG cover cannot render with Content-Type %q", file.ContentType)
	}
	got, err := io.ReadAll(file.Body)
	if err != nil || string(got) != data {
		t.Fatalf("cover bytes changed after content detection: %v", err)
	}
}
