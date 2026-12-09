package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"paperplane/core2/internal/app"
	"paperplane/core2/internal/config"
	"paperplane/core2/internal/contracts"
	"paperplane/core2/internal/domain"
	"paperplane/core2/internal/fileaudit"
	"paperplane/core2/internal/filestore"
	"paperplane/core2/internal/friends"
	"paperplane/core2/internal/httpapi"
	"paperplane/core2/internal/identity"
	"paperplane/core2/internal/images"
	"paperplane/core2/internal/notes"
	"paperplane/core2/internal/postgres"
	"paperplane/core2/internal/reader"
	"paperplane/core2/internal/settings"
	"paperplane/core2/internal/talks"
	"paperplane/core2/internal/taxonomy"
	"paperplane/core2/internal/testsupport"
	"paperplane/core2/internal/turnstile"
)

func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("CORE2_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set CORE2_TEST_DATABASE_URL to an isolated core2_check database")
	}
	u, e := url.Parse(dsn)
	if e != nil || u.Path != "/core2_check" {
		t.Fatal("integration tests require core2_check")
	}
	switch u.Hostname() {
	case "127.0.0.1", "localhost", "::1", "core2-postgres":
	default:
		t.Fatal("integration tests refuse non-isolated database hosts")
	}
	return dsn
}
func snapshot(t *testing.T, c *pgx.Conn) string {
	t.Helper()
	ctx := context.Background()
	tx, e := c.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY"); e != nil {
		t.Fatal(e)
	}
	var schema string
	e = tx.QueryRow(ctx, `SELECT json_build_object(
 'columns',(SELECT json_agg(row_to_json(c) ORDER BY table_schema,table_name,ordinal_position) FROM information_schema.columns c WHERE table_schema IN ('public','media')),
 'constraints',(SELECT json_agg(row_to_json(c) ORDER BY constraint_schema,constraint_name) FROM information_schema.table_constraints c WHERE constraint_schema IN ('public','media')),
 'indexes',(SELECT json_agg(row_to_json(c) ORDER BY schemaname,tablename,indexname) FROM pg_indexes c WHERE schemaname IN ('public','media')),
 'sequences',(SELECT json_agg(row_to_json(c) ORDER BY schemaname,sequencename) FROM pg_sequences c WHERE schemaname IN ('public','media')))::text`).Scan(&schema)
	if e != nil {
		t.Fatal(e)
	}
	rows, e := tx.Query(ctx, "SELECT schemaname,tablename FROM pg_tables WHERE schemaname IN ('public','media') ORDER BY 1,2")
	if e != nil {
		t.Fatal(e)
	}
	var tables [][2]string
	for rows.Next() {
		var a, b string
		if e = rows.Scan(&a, &b); e != nil {
			t.Fatal(e)
		}
		tables = append(tables, [2]string{a, b})
	}
	rows.Close()
	for _, table := range tables {
		var digest string
		query := `SELECT count(*)::text||':'||md5(coalesce(string_agg(md5(row_to_json(t)::text),'' ORDER BY md5(row_to_json(t)::text)),'')) FROM ` + pgx.Identifier{table[0], table[1]}.Sanitize() + ` t`
		if e = tx.QueryRow(ctx, query).Scan(&digest); e != nil {
			t.Fatal(e)
		}
		schema += "\n" + table[0] + "." + table[1] + ":" + digest
	}
	return schema
}

type client struct {
	t          *testing.T
	url, token string
	agent      *http.Client
}

func newClient(t *testing.T, url, token string) client {
	jar, _ := cookiejar.New(nil)
	return client{t, url, token, &http.Client{Jar: jar}}
}

func (c client) envelope(method, path string, body any, admin bool, status int) json.RawMessage {
	c.t.Helper()
	var input io.Reader
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			c.t.Fatal(e)
		}
		input = bytes.NewReader(b)
	}
	req, e := http.NewRequest(method, c.url+path, input)
	if e != nil {
		c.t.Fatal(e)
	}
	req.Header.Set("Content-Type", "application/json")
	if admin {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, e := c.agent.Do(req)
	if e != nil {
		c.t.Fatal(e)
	}
	defer resp.Body.Close()
	if len(resp.Header.Get("X-Request-ID")) != 32 {
		c.t.Errorf("missing request correlation on %s", path)
	}
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != status {
		c.t.Fatalf("%s %s: wanted %d got %d: %s", method, path, status, resp.StatusCode, b)
	}
	if status == 200 {
		assertResponseContract(c.t, method, path, b)
	}
	if status == 204 {
		return nil
	}
	if !strings.Contains(resp.Header.Get("Cache-Control"), "no-store") {
		c.t.Errorf("missing no-store on %s", path)
	}
	return b
}
func (c client) call(method, path string, body any, admin bool, status int) json.RawMessage {
	var result struct {
		Data json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal(c.envelope(method, path, body, admin, status), &result)
	return result.Data
}
func decoded[T any](t *testing.T, b []byte) T {
	t.Helper()
	var v T
	if e := json.Unmarshal(b, &v); e != nil {
		t.Fatal(e)
	}
	return v
}

func TestExistingDatabaseAndBusinessFlows(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()
	conn, e := pgx.Connect(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close(ctx)
	if os.Getenv("CORE2_TEST_INIT_SCHEMA") == "1" {
		data, e := os.ReadFile("testdata/schema.sql")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = conn.Exec(ctx, string(data)); e != nil {
			t.Fatal(e)
		}
	}
	migration, e := os.ReadFile("../../migrations/0001_analytics.sql")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = conn.Exec(ctx, string(migration)); e != nil {
		t.Fatal(e)
	}
	repo, e := postgres.Open(ctx, dsn, 6)
	if e != nil {
		t.Fatal(e)
	}
	defer repo.Close()
	if e = repo.VerifySchema(ctx); e != nil {
		t.Fatal(e)
	}
	secret := make([]byte, 32)
	_, _ = rand.Read(secret)
	cfg := config.Config{Environment: "development", DatabaseURL: dsn, UploadRoot: t.TempDir(), JWTSecret: secret, JWTTTL: time.Hour, ServiceToken: "integration-only-internal-service-token", TurnstileSecret: "isolated-secret", TurnstileHostname: "isolated.example", MaxConnections: 6, MaxUploadBytes: 1 << 20, Storage: "local"}

	cfg.CrawlSecret = []byte("integration-reader-key-independent-random32bytes")
	state, _, redisURL := testsupport.ReaderState(t, reader.DefaultPolicy(), cfg.CrawlSecret)
	cfg.CrawlRedisURL = redisURL
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	before := snapshot(t, conn)
	t.Run("file_audit_is_read_only_and_has_cross_instance_exclusion", func(t *testing.T) {
		held := make(chan struct{})
		release := make(chan struct{})
		done := make(chan error, 1)
		go func() {
			_, e := repo.WithFileAuditLock(ctx, func(context.Context) error { close(held); <-release; return nil })
			done <- e
		}()
		<-held
		acquired, e := repo.WithFileAuditLock(ctx, func(context.Context) error { t.Error("second worker acquired live lock"); return nil })
		close(release)
		if first := <-done; first != nil {
			t.Fatal(first)
		}
		if e != nil || acquired {
			t.Fatal("cross-instance audit exclusion failed", e)
		}
		root := t.TempDir()
		store, e := filestore.NewLocal(root)
		if e != nil {
			t.Fatal(e)
		}
		defer store.Close()
		now := time.Now().UTC()
		for _, key := range []string{"orphan-audit-unique.png", "recent-audit-unique.png"} {
			if e := os.WriteFile(filepath.Join(root, key), []byte("test"), 0600); e != nil {
				t.Fatal(e)
			}
		}
		old := now.Add(-48 * time.Hour)
		if e := os.Chtimes(filepath.Join(root, "orphan-audit-unique.png"), old, old); e != nil {
			t.Fatal(e)
		}
		single, e := postgres.Open(ctx, dsn, 1)
		if e != nil {
			t.Fatal(e)
		}
		defer single.Close()
		report, acquired, e := fileaudit.New(single, store, single).Run(ctx, now)
		if e != nil || !acquired || report.Candidates != 1 || report.Recent != 1 {
			t.Fatalf("audit=%+v error=%v", report, e)
		}
		if _, e := os.Stat(filepath.Join(root, "orphan-audit-unique.png")); e != nil {
			t.Fatal("audit removed candidate")
		}
		if got := snapshot(t, conn); got != before {
			t.Fatal("audit changed business data/schema/sequences")
		}
	})
	t.Run("startup_and_reads_leave_all_existing_data_schema_and_sequences_unchanged", func(t *testing.T) {
		listener, e := net.Listen("tcp", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		cfg.Bind = listener.Addr().String()
		listener.Close()
		runCtx, cancel := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() { done <- app.Run(runCtx, cfg, logger) }()
		defer func() {
			cancel()
			if e := <-done; e != nil {
				t.Error(e)
			}
		}()
		ready := false
		for range 80 {
			resp, e := http.Get("http://" + cfg.Bind + "/health")
			if e == nil {
				resp.Body.Close()
				ready = resp.StatusCode == 200
				if ready {
					break
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		if !ready {
			t.Fatal("application did not become ready")
		}
		token := adminToken(t, repo, identity.NewTokens(secret, time.Hour))
		c := newClient(t, "http://"+cfg.Bind, token)
		for _, path := range []string{"/health", "/api/v2/profile", "/api/v2/social", "/api/v2/notes", "/api/v2/notes/top", "/api/v2/notes/page", "/api/v2/categories", "/api/v2/tags/1", "/api/v2/tags/2", "/api/v2/talks", "/api/v2/friends"} {
			c.call("GET", path, nil, false, 200)
		}
		for _, path := range []string{"/api/v2/admin/notes", "/api/v2/admin/settings", "/api/v2/admin/images", "/api/v2/admin/image-folders"} {
			c.call("GET", path, nil, true, 200)
		}
		c.call("POST", "/api/v2/notes/search", map[string]any{"title": "", "status": "private"}, false, 200)
		if after := snapshot(t, conn); before != after {
			t.Fatal("startup/read requests modified the existing database")
		}
		t.Log("all public/media table contents, schema and sequences unchanged after startup and read requests")
	})
	files, e := filestore.NewLocal(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer files.Close()
	tokens := identity.NewTokens(secret, time.Hour)
	var verifyMu sync.Mutex
	used := map[string]bool{}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		token := r.Form.Get("response")
		verifyMu.Lock()
		accepted := token == "valid-once" && !used[token]
		used[token] = true
		verifyMu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"success": accepted, "hostname": "isolated.example", "action": "admin_login"})
	}))
	defer provider.Close()
	readers, e := reader.New(state, cfg.CrawlSecret, reader.DefaultPolicy(), turnstile.NewEndpoint("isolated-secret", "isolated.example", provider.URL, provider.Client()))
	if e != nil {
		t.Fatal(e)
	}
	defer readers.Close()
	handler := httpapi.New(httpapi.Dependencies{Config: cfg, Reader: readers, Notes: notes.New(repo), Taxonomy: taxonomy.New(repo), Talks: talks.New(repo), Friends: friends.New(repo), Settings: settings.New(repo), Images: images.New(repo, files, cfg.MaxUploadBytes), Identity: identity.New(repo, turnstile.NewEndpoint("isolated-secret", "isolated.example", provider.URL, provider.Client()), tokens), Tokens: tokens, Ping: repo.Ping, Log: logger})
	server := httptest.NewServer(handler)
	defer server.Close()
	c := newClient(t, server.URL, adminToken(t, repo, tokens))
	t.Run("no_java_aliases_and_no_unprotected_admin_routes", func(t *testing.T) {
		local := c
		local.t = t
		for _, path := range []string{"/api/public/notes", "/api/protected/notes", "/api/login/auth"} {
			local.call("GET", path, nil, false, 404)
		}
		local.call("GET", "/api/v2/admin/notes", nil, false, 401)
		req, _ := http.NewRequest("GET", server.URL+"/api/v2/admin/notes", nil)
		req.Header.Set("Authorization", c.token)
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Fatal("bare Java authorization accepted")
		}
		local.call("GET", "/api/v2/notes/page?page=0", nil, false, 400)
	})
	t.Run("articles_visibility_search_patch_and_category_integrity", func(t *testing.T) {
		local := c
		local.t = t
		local.call("POST", "/api/v2/admin/categories", contracts.SaveCategoryRequest{CategoryTitle: "core2test", PathName: "core2-test", Icon: "", Introduce: "isolated fixture", Color: "#123456"}, true, 200)
		var category int64
		if e = conn.QueryRow(ctx, "SELECT category_key FROM public.categories WHERE category_title='core2test'").Scan(&category); e != nil {
			t.Fatal(e)
		}
		defer conn.Exec(ctx, "DELETE FROM public.categories WHERE category_key=$1", category)
		defer conn.Exec(ctx, "DELETE FROM public.notes WHERE note_category=$1", category)
		local.call("PATCH", fmt.Sprintf("/api/v2/admin/categories/%d", category), contracts.SaveCategoryRequest{CategoryTitle: "core2test", PathName: "core2-updated", Introduce: "updated fixture", Color: "#123456"}, true, 200)
		input := map[string]any{"noteTitle": "Core2 integration article", "noteContent": "body", "description": "description", "cover": "/uploads/test.png", "noteCategory": category, "noteTags": "", "isTop": 0, "status": "public", "publishTime": "2026-10-18 12:34:56"}
		for _, field := range []string{"createTime", "updateTime", "noteKey", "noteCategoryName"} {
			bad := map[string]any{}
			for k, v := range input {
				bad[k] = v
			}
			bad[field] = "forged"
			local.call("POST", "/api/v2/admin/notes", bad, true, 400)
		}
		local.call("POST", "/api/v2/admin/notes", input, true, 200)
		var id int64
		if e = conn.QueryRow(ctx, "SELECT note_key FROM public.notes WHERE note_category=$1", category).Scan(&id); e != nil {
			t.Fatal(e)
		}
		path := fmt.Sprintf("/api/v2/notes/%d", id)
		n := decoded[notes.Note](t, local.call("GET", path, nil, false, 200))
		if n.NoteContent != "body" {
			t.Fatal("single article omitted content")
		}
		if bytes.Contains(local.call("GET", "/api/v2/admin/notes", nil, true, 200), []byte(`"noteContent"`)) {
			t.Fatal("admin list contains body")
		}
		if bytes.Contains(local.call("POST", "/api/v2/admin/notes/search", map[string]any{"title": "Core2 integration"}, true, 200), []byte(`"noteContent"`)) {
			t.Fatal("admin search contains body")
		}
		adminDetail := decoded[notes.Note](t, local.call("GET", fmt.Sprintf("/api/v2/admin/notes/%d", id), nil, true, 200))
		if adminDetail.NoteContent != "body" {
			t.Fatal("admin detail lost body")
		}
		local.call("PATCH", fmt.Sprintf("/api/v2/admin/notes/%d", id), map[string]any{"noteTitle": "forged change", "updateTime": "2000-01-01 00:00:00"}, true, 400)
		for _, listPath := range []string{"/api/v2/notes", "/api/v2/notes/top", "/api/v2/notes/page"} {
			if bytes.Contains(local.call("GET", listPath, nil, false, 200), []byte(`"noteContent"`)) {
				t.Fatal("public list leaked article bodies", listPath)
			}
		}
		if bytes.Contains(local.call("POST", "/api/v2/notes/search", map[string]any{"title": "Core2 integration"}, false, 200), []byte(`"noteContent"`)) {
			t.Fatal("search leaked article bodies")
		}
		local.call("PATCH", fmt.Sprintf("/api/v2/admin/notes/%d", id), map[string]any{}, true, 400)
		if n.PublishTime.Format(domain.TimeLayout) != "2026-10-18 12:34:56" {
			t.Fatal("stored timestamp shifted")
		}
		local.call("DELETE", "/api/v2/admin/categories", []int64{category}, true, 409)
		for _, state := range []string{"private", "draft"} {
			local.call("PATCH", fmt.Sprintf("/api/v2/admin/notes/%d", id), map[string]any{"status": state}, true, 200)
			local.call("GET", path, nil, false, 404)
			local.call("GET", fmt.Sprintf("/api/v2/admin/notes/%d", id), nil, true, 200)
			list := decoded[[]notes.Note](t, local.call("POST", "/api/v2/notes/search", map[string]any{"status": state}, false, 200))
			if len(list) != 0 {
				t.Fatal("private/draft article leaked")
			}
		}
		local.call("PATCH", fmt.Sprintf("/api/v2/admin/notes/%d", id), map[string]any{"status": "public", "isTop": 1}, true, 200)
		result := decoded[[]notes.Note](t, local.call("POST", "/api/v2/notes/search", map[string]any{"title": "' OR TRUE --"}, false, 200))
		if len(result) != 0 {
			t.Fatal("SQL injection changed search semantics")
		}
		local.call("POST", "/api/v2/admin/notes/search", map[string]any{"categories": "core2test"}, true, 200)
		local.call("DELETE", "/api/v2/admin/notes", []int64{id}, true, 200)
		local.call("GET", path, nil, false, 404)
	})
	t.Run("resource_writes_reject_server_owned_fields", func(t *testing.T) {
		local := c
		local.t = t
		for _, test := range []struct{ path, body string }{
			{"/api/v2/admin/categories", `{"categoryTitle":"forged","categoryKey":9000}`},
			{"/api/v2/admin/categories", `{"categoryTitle":"forged","noteCount":99}`},
			{"/api/v2/admin/talks", `{"talkTitle":"forged","content":"x","createTime":"2000-01-01 00:00:00"}`},
			{"/api/v2/admin/talks", `{"talkTitle":"forged","content":"x","updateTime":"2000-01-01 00:00:00"}`},
			{"/api/v2/admin/friends", `{"siteName":"forged","siteUrl":"https://example.test","friendKey":5}`},
			{"/api/v2/admin/tags/1", `{"title":"forged","level":2}`},
			{"/api/v2/admin/tags/1", `{"title":"forged","tagKey":9000}`},
		} {
			local.call("POST", test.path, json.RawMessage(test.body), true, 400)
		}
	})
	t.Run("tags_talks_and_friends", func(t *testing.T) {
		local := c
		local.t = t
		local.call("POST", "/api/v2/admin/tags/1", contracts.CreateTagRequest{Title: "core2-parent", Color: "#123456"}, true, 200)
		var parent int64
		_ = conn.QueryRow(ctx, "SELECT tag_key FROM public.tag_level_1 WHERE title='core2-parent'").Scan(&parent)
		defer conn.Exec(ctx, "DELETE FROM public.tag_level_1 WHERE tag_key=$1", parent)
		defer conn.Exec(ctx, "DELETE FROM public.tag_level_2 WHERE tag_key=900000001")
		local.call("POST", "/api/v2/admin/tags/2", contracts.CreateTagRequest{TagKey: 900000001, Title: "core2-child", Color: "#ffffff", FatherTag: "core2-parent"}, true, 200)
		local.call("DELETE", "/api/v2/admin/tags", contracts.DeleteTagsRequest{LevelOne: []int64{parent}}, true, 409)
		local.call("DELETE", "/api/v2/admin/tags", contracts.DeleteTagsRequest{LevelOne: []int64{parent}, LevelTwo: []int64{900000001}}, true, 200)
		talkBefore := time.Now().In(domain.Location).Add(-time.Second).Format(domain.TimeLayout)
		local.call("POST", "/api/v2/admin/talks", contracts.SaveTalkRequest{TalkTitle: "core2-talk", Content: "hello"}, true, 200)
		var talk int64
		_ = conn.QueryRow(ctx, "SELECT talk_key FROM public.talks WHERE talk_title='core2-talk'").Scan(&talk)
		defer conn.Exec(ctx, "DELETE FROM public.talks WHERE talk_key=$1", talk)
		local.call("PATCH", fmt.Sprintf("/api/v2/admin/talks/%d", talk), contracts.SaveTalkRequest{TalkTitle: "updated core2-talk", Content: "updated"}, true, 200)
		listed := decoded[[]contracts.Talk](t, local.call("GET", "/api/v2/talks", nil, false, 200))
		found := false
		for _, v := range listed {
			if v.TalkKey == talk {
				found = true
				if v.CreateTime == nil || v.UpdateTime == nil || *v.CreateTime < talkBefore || *v.UpdateTime < *v.CreateTime {
					t.Fatal("server-owned talk times invalid", v)
				}
			}
		}
		if !found {
			t.Fatal("new talk absent")
		}
		local.call("DELETE", fmt.Sprintf("/api/v2/admin/talks/%d", talk), nil, true, 200)
		friend := contracts.CreateFriendRequest{SiteName: "core2-test", SiteURL: "https://core2.example", Avatar: "/uploads/a.png", Status: 1}
		local.call("POST", "/api/v2/admin/friends", friend, true, 200)
		local.call("POST", "/api/v2/admin/friends", friend, true, 409)
		var id int64
		_ = conn.QueryRow(ctx, "SELECT friend_key FROM public.friends WHERE site_name='core2-test'").Scan(&id)
		local.call("DELETE", "/api/v2/admin/friends", []int64{id}, true, 200)
	})
	t.Run("streamed_images_folders_move_delete_and_traversal", func(t *testing.T) {
		local := c
		local.t = t
		data, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aU1cAAAAASUVORK5CYII=")
		local.call("POST", "/api/v2/admin/image-folders", map[string]string{"folderName": "core2-images"}, true, 200)
		var body bytes.Buffer
		m := multipart.NewWriter(&body)
		part, _ := m.CreateFormFile("file", "unsafe-original.png")
		_, _ = part.Write(data)
		_ = m.WriteField("folderName", "core2-images")
		_ = m.Close()
		req, _ := http.NewRequest("POST", server.URL+"/api/v2/admin/images", &body)
		req.Header.Set("Content-Type", m.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+c.token)
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("upload: %d %s", resp.StatusCode, b)
		}
		var uploaded struct{ Data string }
		_ = json.Unmarshal(b, &uploaded)
		defer conn.Exec(ctx, "DELETE FROM public.image_folders WHERE folder_name IN ('core2-images','core2-moved')")
		fileResp, e := http.Get(server.URL + uploaded.Data)
		if e != nil {
			t.Fatal(e)
		}
		actual, _ := io.ReadAll(fileResp.Body)
		fileResp.Body.Close()
		if !bytes.Equal(actual, data) {
			t.Fatal("download differs")
		}
		local.call("PUT", "/api/v2/admin/images/folder", contracts.MoveImagesRequest{ImageURLs: []string{uploaded.Data}, FolderName: "core2-moved"}, true, 200)
		local.call("GET", "/api/v2/admin/images?folderName=core2-moved", nil, true, 200)
		local.call("DELETE", "/api/v2/admin/images", []string{uploaded.Data}, true, 200)
		gone, e := http.Get(server.URL + uploaded.Data)
		if e != nil {
			t.Fatal(e)
		}
		gone.Body.Close()
		if gone.StatusCode != 404 {
			t.Fatal("deleted file still public")
		}
		attack, e := http.Get(server.URL + "/uploads/..%2f..%2fsecret")
		if e != nil {
			t.Fatal(e)
		}
		attack.Body.Close()
		if attack.StatusCode == 200 {
			t.Fatal("path traversal succeeded")
		}
	})
	t.Run("settings_transaction_login_and_rust_introspection", func(t *testing.T) {
		local := c
		local.t = t
		original, e := repo.GetSettings(ctx)
		if e != nil {
			t.Fatal(e)
		}
		oldHash := identity.Digest(original.UserAccount)
		oldAccount, e := repo.FindAccount(ctx, oldHash)
		if e != nil || oldAccount.Username == "" {
			t.Fatal("existing account does not match site settings")
		}
		defer func() {
			if e := repo.SaveSettings(ctx, original, &oldAccount, settings.SecretPatch{OpenAIToken: &original.OpenAIToken, NeteaseCookies: &original.NeteaseCookies, GithubToken: &original.GithubToken}); e != nil {
				t.Error(e)
			}
		}()
		duplicateHash := identity.Digest("core2-duplicate")
		if _, e = conn.Exec(ctx, "INSERT INTO public.app_user(username,password) VALUES($1,$2)", duplicateHash, oldAccount.PasswordHash); e != nil {
			t.Fatal(e)
		}
		defer conn.Exec(ctx, "DELETE FROM public.app_user WHERE username=$1", duplicateHash)
		candidate := original
		candidate.BlogTitle = "must rollback"
		candidate.UserAccount = "core2-duplicate"
		candidate.UserPassword = "new-test-password"
		local.call("PUT", "/api/v2/admin/settings", settingsInput(candidate), true, 409)
		after, e := repo.GetSettings(ctx)
		if e != nil || after.BlogTitle != original.BlogTitle || after.UserAccount != original.UserAccount {
			t.Fatal("failed credentials update partially committed")
		}
		if _, e = conn.Exec(ctx, "INSERT INTO public.web_info(blog_title) VALUES('core2-duplicate-site')"); e != nil {
			t.Fatal(e)
		}
		defer conn.Exec(ctx, "DELETE FROM public.web_info WHERE blog_title='core2-duplicate-site'")
		candidate = original
		candidate.BlogTitle = "core2-duplicate-site"
		candidate.UserAccount = "core2-newaccount"
		candidate.UserPassword = "new-test-password"
		local.call("PUT", "/api/v2/admin/settings", settingsInput(candidate), true, 409)
		unchanged, e := repo.FindAccount(ctx, oldHash)
		if e != nil || unchanged.PasswordHash != oldAccount.PasswordHash {
			t.Fatal("settings failure did not roll back the preceding account update")
		}
		candidate = original
		candidate.UserAccount = "core2-newaccount"
		candidate.UserPassword = "new-test-password"
		local.call("PUT", "/api/v2/admin/settings", settingsInput(candidate), true, 200)
		local.call("GET", "/api/v2/admin/settings", nil, true, 401)
		local.token = adminToken(t, repo, tokens)
		got := local.call("GET", "/api/v2/admin/settings", nil, true, 200)
		if bytes.Contains(got, []byte("userPassword")) {
			t.Fatal("password returned")
		}
		credential := contracts.LoginRequest{Username: "core2-newaccount", Password: "new-test-password", TurnstileToken: "valid-once"}
		token := decoded[string](t, local.call("POST", "/api/v2/sessions", credential, false, 200))
		local.call("POST", "/api/v2/sessions", credential, false, 401)
		req, _ := http.NewRequest("POST", server.URL+"/api/internal/auth/introspect", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-PaperPlane-Service-Token", cfg.ServiceToken)
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		resp.Body.Close()
		if resp.StatusCode != 204 {
			t.Fatalf("Rust contract: %d", resp.StatusCode)
		}
		req.Header.Set("X-PaperPlane-Service-Token", "wrong")
		resp, e = http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Fatal("bad internal token accepted")
		}
	})
	t.Run("upload_registration_failure_compensates_file", func(t *testing.T) {
		root := t.TempDir()
		local, e := filestore.NewLocal(root)
		if e != nil {
			t.Fatal(e)
		}
		defer local.Close()
		svc := images.New(failedImageRepository{Repository: repo}, local, 1024)
		if _, e = svc.Upload(ctx, "fixture", strings.NewReader("image"), 5, "image/png"); e == nil {
			t.Fatal("failed registration accepted")
		}
		entries, _ := os.ReadDir(root)
		if len(entries) != 0 {
			t.Fatal("orphan upload retained")
		}
	})
	t.Run("database_limits_and_write_only_secrets", func(t *testing.T) {
		local := c
		local.t = t
		var category int64
		if e := conn.QueryRow(ctx, `INSERT INTO public.categories(category_title,path_name,introduce,icon,color) VALUES('core2limit','core2-limit','','','#ffffff') RETURNING category_key`).Scan(&category); e != nil {
			t.Fatal(e)
		}
		defer conn.Exec(ctx, "DELETE FROM public.categories WHERE category_key=$1", category)
		defer conn.Exec(ctx, "DELETE FROM public.notes WHERE note_category=$1", category)
		if _, e := conn.Exec(ctx, `INSERT INTO public.notes(note_title,note_content,description,cover,note_category,note_tags,is_top,status,create_time,publish_time,update_time) SELECT 'core2-limit-'||n,'body','','',$1,'',1,'public',localtimestamp,localtimestamp,localtimestamp FROM generate_series(1,105) n`, category); e != nil {
			t.Fatal(e)
		}
		for _, path := range []string{"/api/v2/notes", "/api/v2/notes/top", "/api/v2/admin/notes"} {
			got := decoded[[]contracts.NoteSummary](t, local.call("GET", path, nil, strings.Contains(path, "admin"), 200))
			if len(got) != 100 {
				t.Fatal("list not bounded", path, len(got))
			}
		}
		if got := decoded[[]contracts.NoteSummary](t, local.call("POST", "/api/v2/notes/search", map[string]string{"title": "core2-limit-"}, false, 200)); len(got) != 100 {
			t.Fatal("unbounded search", len(got))
		}
		seen := map[int64]bool{}
		for page := 1; page <= 6; page++ {
			result := decoded[contracts.PagedEnvelope[contracts.NoteSummary]](t, local.envelope("POST", "/api/v2/notes/search", contracts.SearchNotesRequest{Title: "core2-limit-", Page: page, PageSize: 20}, false, 200))
			if result.Total != 105 || result.Page != page || result.PageSize != 20 {
				t.Fatalf("incorrect filtered page metadata: %+v", result)
			}
			for _, note := range result.Data {
				if seen[note.NoteKey] {
					t.Fatal("duplicate between pages")
				}
				seen[note.NoteKey] = true
			}
		}
		if len(seen) != 105 {
			t.Fatal("articles beyond 100 are unreachable", len(seen))
		}
		emptyPage := decoded[contracts.PagedEnvelope[contracts.NoteSummary]](t, local.envelope("POST", "/api/v2/admin/notes/search", contracts.SearchNotesRequest{Title: "core2-limit-", Page: 7, PageSize: 20}, true, 200))
		if len(emptyPage.Data) != 0 || emptyPage.Total != 105 {
			t.Fatal("empty page lost total")
		}
		for _, query := range []string{"page=0", "page=-1", "page=no", "page=1&page=2", "pageSize=101"} {
			local.call("GET", "/api/v2/notes?"+query, nil, false, 400)
		}
		local.call("POST", "/api/v2/notes/search", contracts.SearchNotesRequest{Page: -1}, false, 400)
		if _, e := conn.Exec(ctx, "UPDATE public.notes SET status='private' WHERE note_category=$1 AND note_key=(SELECT min(note_key) FROM public.notes WHERE note_category=$1)", category); e != nil {
			t.Fatal(e)
		}
		for _, admin := range []bool{false, true} {
			path := "/api/v2/notes/search"
			want := int64(104)
			if admin {
				path = "/api/v2/admin/notes/search"
				want = 105
			}
			result := decoded[contracts.PagedEnvelope[contracts.NoteSummary]](t, local.envelope("POST", path, contracts.SearchNotesRequest{Title: "core2-limit-", Page: 6, PageSize: 20}, admin, 200))
			if result.Total != want || int64(len(result.Data)) != want-100 {
				t.Fatal("pagination total leaked hidden content or ignored visibility", result.Total)
			}
		}
		if _, e := conn.Exec(ctx, `INSERT INTO public.talks(talk_title,content,create_time,update_time) SELECT 'core2-limit-'||n,'body',localtimestamp,localtimestamp FROM generate_series(1,105) n`); e != nil {
			t.Fatal(e)
		}
		defer conn.Exec(ctx, `DELETE FROM public.talks WHERE talk_title LIKE 'core2-limit-%'`)
		if got := decoded[[]contracts.Talk](t, local.call("GET", "/api/v2/talks", nil, false, 200)); len(got) != 100 {
			t.Fatal("unbounded talks", len(got))
		}
		first := decoded[contracts.PagedEnvelope[contracts.Talk]](t, local.envelope("GET", "/api/v2/talks?page=1&pageSize=100", nil, false, 200))
		second := decoded[contracts.PagedEnvelope[contracts.Talk]](t, local.envelope("GET", "/api/v2/talks?page=2&pageSize=100", nil, false, 200))
		if first.Total < 105 || first.Total != second.Total || len(second.Data) == 0 {
			t.Fatal("talk pagination beyond 100 failed")
		}
		ids := map[int64]bool{}
		for _, v := range first.Data {
			ids[v.TalkKey] = true
		}
		for _, v := range second.Data {
			if ids[v.TalkKey] {
				t.Fatal("duplicate talk between pages")
			}
		}
		original, e := repo.GetSettings(ctx)
		if e != nil {
			t.Fatal(e)
		}
		defer repo.SaveSettings(ctx, original, nil, settings.SecretPatch{OpenAIToken: &original.OpenAIToken, NeteaseCookies: &original.NeteaseCookies, GithubToken: &original.GithubToken})
		request := settingsInput(original)
		token := "unit-secret-must-not-return"
		request.GithubToken = &token
		local.call("PUT", "/api/v2/admin/settings", request, true, 200)
		got := local.call("GET", "/api/v2/admin/settings", nil, true, 200)
		if bytes.Contains(got, []byte(token)) || bytes.Contains(got, []byte(`"githubToken":`)) || !decoded[contracts.Settings](t, got).GithubTokenConfigured {
			t.Fatal("secret response leaked")
		}
		local.call("PUT", "/api/v2/admin/settings", settingsInput(original), true, 200)
		current, e := repo.GetSettings(ctx)
		if e != nil || current.GithubToken != token {
			t.Fatal("ordinary update overwrote secret", e)
		}
		empty := ""
		request.GithubToken = &empty
		local.call("PUT", "/api/v2/admin/settings", request, true, 200)
		if decoded[contracts.Settings](t, local.call("GET", "/api/v2/admin/settings", nil, true, 200)).GithubTokenConfigured {
			t.Fatal("explicit secret clear ignored")
		}
	})
	t.Run("schema_is_still_the_existing_schema", func(t *testing.T) {
		// Business fixture writes advance sequences. They must never introduce tables/columns.
		var introduced int
		if e := conn.QueryRow(ctx, "SELECT count(*) FROM pg_tables WHERE schemaname='public' AND tablename LIKE 'core2_%'").Scan(&introduced); e != nil || introduced != 0 {
			t.Fatal("Go introduced schema objects")
		}
		if _, e = os.Stat(filepath.Join(cfg.UploadRoot, "irrelevant")); e == nil {
			t.Fatal("unexpected file")
		}
	})
}

type failedImageRepository struct{ images.Repository }

func (failedImageRepository) RegisterImage(context.Context, string, string) error {
	return domain.Fail(domain.Conflict, "injected registration failure")
}

func settingsInput(v settings.Settings) contracts.UpdateSettingsRequest {
	return contracts.UpdateSettingsRequest{SiteSettings: contracts.SiteSettings{BlogTitle: v.BlogTitle, BlogAuthor: v.BlogAuthor, BlogDomain: v.BlogDomain, UserAccount: v.UserAccount, UserAvatar: v.UserAvatar, Social: contracts.Social{SocialGithub: v.SocialGithub, SocialEmail: v.SocialEmail, SocialBilibili: v.SocialBilibili, SocialQQ: v.SocialQQ, SocialNeteaseCloud: v.SocialNeteaseCloud}}, UserPassword: v.UserPassword}
}

func adminToken(t *testing.T, repo *postgres.Store, tokens *identity.Tokens) string {
	t.Helper()
	v, e := repo.GetSettings(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	a, e := repo.FindAccount(context.Background(), identity.Digest(v.UserAccount))
	if e != nil || a.Username == "" {
		t.Fatal("missing fixture account", e)
	}
	return tokens.Issue(a)
}
