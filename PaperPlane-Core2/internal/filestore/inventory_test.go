package filestore

import (
	"context"
	"fmt"
	"github.com/aliyun/aliyun-oss-go-sdk/oss"
	"net/http"
	"net/http/httptest"
	"os"
	"paperplane/core2/internal/fileaudit"
	"path/filepath"
	"strings"
	"testing"
)

func TestInventoryPagesStayInsideOwnedRoot(t *testing.T) {
	root := t.TempDir()
	store, e := NewLocal(root)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	for i := 0; i < fileaudit.PageSize+3; i++ {
		f, e := os.CreateTemp(root, "image-*.png")
		if e != nil {
			t.Fatal(e)
		}
		f.Close()
	}
	if e := os.Mkdir(filepath.Join(root, "directory.png"), 0700); e != nil {
		t.Fatal(e)
	}
	_ = os.Symlink(t.TempDir(), filepath.Join(root, "outside.png"))
	_ = os.WriteFile(filepath.Join(root, ".private"), []byte("skip"), 0600)
	count := 0
	pages := 0
	if e := store.Walk(context.Background(), func(objects []fileaudit.Object) error {
		if len(objects) > fileaudit.PageSize {
			t.Fatal("unbounded page")
		}
		for _, v := range objects {
			if v.Modified.IsZero() {
				t.Fatal("missing mtime")
			}
			exists, e := store.Exists(context.Background(), v.Key)
			if e != nil || !exists {
				t.Fatal("inventory points outside storage", e)
			}
		}
		count += len(objects)
		pages++
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	if count != fileaudit.PageSize+3 || pages < 2 {
		t.Fatal("bad inventory count", count, pages)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if e := store.Walk(cancelled, func([]fileaudit.Object) error { return nil }); e == nil {
		t.Fatal("ignored cancelled scan")
	}
}

func TestOSSInventoryUsesBoundedPagesAndOwnedPrefix(t *testing.T) {
	pages := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "HEAD" {
			if !strings.HasSuffix(r.URL.Path, "/images/a.png") {
				w.WriteHeader(404)
			}
			return
		}
		if r.URL.Query().Get("prefix") != "images/" || r.URL.Query().Get("max-keys") != "200" {
			t.Error("unbounded or wrong-prefix OSS scan")
		}
		pages++
		if pages == 1 {
			fmt.Fprint(w, `<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>next</NextContinuationToken><Contents><Key>images/a.png</Key><LastModified>2026-10-01T00:00:00.000Z</LastModified></Contents><Contents><Key>images/sub/nested.png</Key><LastModified>2026-10-01T00:00:00.000Z</LastModified></Contents></ListBucketResult>`)
			return
		}
		if r.URL.Query().Get("continuation-token") != "next" {
			t.Error("OSS cursor not advanced")
		}
		fmt.Fprint(w, `<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>images/b.png</Key><LastModified>2026-10-01T00:00:00.000Z</LastModified></Contents></ListBucketResult>`)
	}))
	defer server.Close()
	client, e := oss.New(server.URL, "isolated-access", "isolated-secret", oss.UseCname(true))
	if e != nil {
		t.Fatal(e)
	}
	bucket, e := client.Bucket("test")
	if e != nil {
		t.Fatal(e)
	}
	store := &OSS{bucket: bucket, prefix: "images/", public: "https://owned.example/images/"}
	count := 0
	if e = store.Walk(context.Background(), func(objects []fileaudit.Object) error {
		for _, v := range objects {
			if v.Modified.IsZero() {
				t.Fatal("missing OSS modification time")
			}
			count++
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	if count != 2 || pages != 2 {
		t.Fatal("incorrect OSS inventory", count, pages)
	}
	exists, e := store.Exists(context.Background(), "a.png")
	if e != nil || !exists {
		t.Fatal("existing object missing", e)
	}
	exists, e = store.Exists(context.Background(), "missing.png")
	if e != nil || exists {
		t.Fatal("missing object exists", e)
	}
}
