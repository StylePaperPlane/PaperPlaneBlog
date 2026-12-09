package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"net/http/httptest"
	"paperplane/core2/internal/config"
	"paperplane/core2/internal/httpapi"
	"paperplane/core2/internal/identity"
	"paperplane/core2/internal/notes"
	"paperplane/core2/internal/postgres"
	"paperplane/core2/internal/taxonomy"
	"sync"
	"testing"
	"time"
)

func TestConcurrentCategoryDeletionCannotOrphanArticles(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()
	conn, e := pgx.Connect(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close(ctx)
	repo, e := postgres.Open(ctx, dsn, 6)
	if e != nil {
		t.Fatal(e)
	}
	defer repo.Close()
	tax := taxonomy.New(repo)
	if e = tax.SaveCategory(ctx, 0, taxonomy.Category{CategoryTitle: "core2race", PathName: "core2-race", Color: "#ffffff"}); e != nil {
		t.Fatal(e)
	}
	var category int64
	if e = conn.QueryRow(ctx, "SELECT category_key FROM public.categories WHERE category_title='core2race'").Scan(&category); e != nil {
		t.Fatal(e)
	}
	defer conn.Exec(ctx, "DELETE FROM public.categories WHERE category_key=$1", category)
	defer conn.Exec(ctx, "DELETE FROM public.notes WHERE note_category=$1", category)
	tokens := identity.NewTokens([]byte("concurrent-articles-test-secret-32bytes"), time.Hour)
	server := httptest.NewServer(httpapi.New(httpapi.Dependencies{Config: config.Config{MaxUploadBytes: 1 << 20}, Notes: notes.New(repo), Taxonomy: tax, Tokens: tokens, Identity: identity.New(repo, nil, tokens)}))
	defer server.Close()
	statuses := make(chan int, 13)
	start := make(chan struct{})
	var group sync.WaitGroup
	for i := range 12 {
		group.Go(func() {
			<-start
			b, _ := json.Marshal(map[string]any{"noteTitle": fmt.Sprintf("Core2 concurrent %d", i), "noteContent": "body", "description": "", "cover": "", "noteCategory": category, "status": "public"})
			req, _ := http.NewRequest("POST", server.URL+"/api/v2/admin/notes", bytes.NewReader(b))
			req.Header.Set("Authorization", "Bearer "+adminToken(t, repo, tokens))
			resp, e := http.DefaultClient.Do(req)
			if e != nil {
				statuses <- 0
				return
			}
			resp.Body.Close()
			statuses <- resp.StatusCode
		})
	}
	group.Go(func() {
		<-start
		b, _ := json.Marshal([]int64{category})
		req, _ := http.NewRequest("DELETE", server.URL+"/api/v2/admin/categories", bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+adminToken(t, repo, tokens))
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			statuses <- 0
			return
		}
		resp.Body.Close()
		statuses <- resp.StatusCode
	})
	close(start)
	group.Wait()
	close(statuses)
	for status := range statuses {
		if status != 200 && status != 404 && status != 409 {
			t.Fatalf("unexpected concurrent result %d", status)
		}
	}
	var orphans int
	e = conn.QueryRow(ctx, "SELECT count(*) FROM public.notes n LEFT JOIN public.categories c ON c.category_key=n.note_category WHERE n.note_category=$1 AND c.category_key IS NULL", category).Scan(&orphans)
	if e != nil || orphans != 0 {
		t.Fatal("concurrent deletion orphaned articles")
	}
}
