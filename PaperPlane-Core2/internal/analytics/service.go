package analytics

import (
	"context"
	"sort"
	"strconv"
	"time"

	"paperplane/core2/internal/domain"
)

const Site = "site"

type Item struct {
	ID    int64
	Title string
}

type Counter struct {
	Lifetime int64
	Days     [7]int64
}

type Entry struct {
	Item
	Counter
}

type Report struct {
	Dates    [7]string
	Site     Counter
	Articles []Entry
	Music    []Entry
}

type ArticleCatalog interface {
	AnalyticsArticles(context.Context) ([]Item, error)
}

type MusicCatalog interface {
	AnalyticsMusic(context.Context) ([]Item, error)
	ActivePlayback(context.Context, string) (int64, error)
}

type Store interface {
	Increment(ctx context.Context, day string, fields []string, playback string) error
	Snapshot(ctx context.Context, days [7]string) (map[string]Counter, error)
}

type Service struct {
	store    Store
	articles ArticleCatalog
	music    MusicCatalog
	now      func() time.Time
}

func New(store Store, articles ArticleCatalog, music MusicCatalog) *Service {
	return &Service{store: store, articles: articles, music: music, now: time.Now}
}

func field(kind string, id int64) string { return kind + ":" + strconv.FormatInt(id, 10) }

func (s *Service) increment(ctx context.Context, fields []string, lease string) error {
	now := s.now().In(domain.Location)
	return s.store.Increment(ctx, now.Format(time.DateOnly), fields, lease)
}

func (s *Service) Visit(ctx context.Context, article int64) error {
	fields := []string{Site}
	if article > 0 {
		fields = append(fields, field("article", article))
	}
	return s.increment(ctx, fields, "")
}

func (s *Service) Play(ctx context.Context, lease string) error {
	if s.music == nil {
		return domain.Fail(domain.Unavailable, "Music analytics is not configured")
	}
	id, err := s.music.ActivePlayback(ctx, lease)
	if err != nil {
		return err
	}
	return s.increment(ctx, []string{field("music", id)}, lease)
}

func (s *Service) Report(ctx context.Context) (Report, error) {
	articles, err := s.articles.AnalyticsArticles(ctx)
	if err != nil {
		return Report{}, err
	}
	var music []Item
	musicActive := s.music != nil
	if s.music != nil {
		music, err = s.music.AnalyticsMusic(ctx)
		if err != nil {
			musicActive = false
		}
	}
	now := s.now().In(domain.Location)
	var report Report
	for i := range report.Dates {
		report.Dates[i] = now.AddDate(0, 0, i-6).Format(time.DateOnly)
	}
	counters, err := s.store.Snapshot(ctx, report.Dates)
	if err != nil {
		return Report{}, err
	}
	report.Site = counters[Site]
	report.Articles = ranked(articles, counters, "article")
	report.Music = ranked(music, counters, "music")
	if !musicActive {
		report.Music = nil
	}
	return report, nil
}

func ranked(items []Item, counters map[string]Counter, kind string) []Entry {
	entries := make([]Entry, 0, len(items))
	for _, item := range items {
		entries = append(entries, Entry{Item: item, Counter: counters[field(kind, item.ID)]})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Lifetime == entries[j].Lifetime {
			return entries[i].ID < entries[j].ID
		}
		return entries[i].Lifetime > entries[j].Lifetime
	})
	return entries
}
