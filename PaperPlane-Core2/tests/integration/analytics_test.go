package integration

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"paperplane/core2/internal/analytics"
	"paperplane/core2/internal/httpapi"
	"paperplane/core2/internal/postgres"
)

type analyticsCatalog struct{}

func (analyticsCatalog) AnalyticsArticles(context.Context) ([]analytics.Item, error) {
	return []analytics.Item{{ID: 11, Title: "Article eleven"}, {ID: 22, Title: "No visits"}}, nil
}
func (analyticsCatalog) AnalyticsMusic(context.Context) ([]analytics.Item, error) {
	return []analytics.Item{{ID: 11, Title: "Track eleven"}, {ID: 22, Title: "No plays"}}, nil
}
func (analyticsCatalog) ActivePlayback(_ context.Context, lease string) (int64, error) {
	if lease != "90e5f3ee-594f-469f-b31e-d4dafc9c0310" {
		return 0, fmt.Errorf("lease not found")
	}
	return 11, nil
}

func TestAnalyticsPersistenceAndConcurrentDeduplication(t *testing.T) {
	dsn := testDSN(t)
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	migration, err := os.ReadFile("../../migrations/0001_analytics.sql")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err = conn.Exec(ctx, string(migration)); err != nil {
			t.Fatal(err)
		}
	}
	one, err := postgres.Open(ctx, dsn, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer one.Close()
	two, err := postgres.Open(ctx, dsn, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer two.Close()
	catalog := analyticsCatalog{}
	services := []*analytics.Service{analytics.New(one, catalog, catalog), analytics.New(two, catalog, catalog)}
	before, err := services[0].Report(ctx)
	if err != nil {
		t.Fatal(err)
	}
	lease := "90e5f3ee-594f-469f-b31e-d4dafc9c0310"
	var exists bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM blog_analytics.play_events WHERE lease_digest=sha256($1::text::bytea))", lease).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	var parallel sync.WaitGroup
	for i := range 30 {
		parallel.Add(1)
		go func() {
			defer parallel.Done()
			service := services[i%len(services)]
			if err := service.Visit(ctx, 11); err != nil {
				t.Error(err)
			}
			if err := service.Play(ctx, lease); err != nil {
				t.Error(err)
			}
		}()
	}
	parallel.Wait()
	if err := services[1].Visit(ctx, 0); err != nil {
		t.Fatal(err)
	}
	earlier := time.Now().AddDate(0, 0, -8).Format(time.DateOnly)
	if err := one.Increment(ctx, earlier, []string{analytics.Site}, ""); err != nil {
		t.Fatal(err)
	}
	after, err := analytics.New(two, catalog, catalog).Report(ctx)
	if err != nil {
		t.Fatal(err)
	}
	plays := int64(1)
	if exists {
		plays = 0
	}
	if after.Site.Lifetime-before.Site.Lifetime != 32 || after.Site.Days[6]-before.Site.Days[6] != 31 ||
		after.Articles[0].Lifetime-before.Articles[0].Lifetime != 30 ||
		after.Music[0].Lifetime-before.Music[0].Lifetime != plays ||
		after.Articles[1].Lifetime != 0 || after.Music[1].Lifetime != 0 {
		t.Fatalf("unexpected analytics totals: before %+v, after %+v", before, after)
	}
	handler := httpapi.New(httpapi.Dependencies{Analytics: services[0]})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v2/admin/analytics", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("public analytics request returned %d", w.Code)
	}
}
