package postgres

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"paperplane/core2/internal/analytics"
)

func OpenAnalyticsMedia(dsn string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 2
	cfg.MinConns = 0
	cfg.ConnConfig.ConnectTimeout = 2 * time.Second
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "1500"
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) VerifyAnalytics(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `SELECT
		(SELECT count FROM blog_analytics.totals LIMIT 1),
		(SELECT count FROM blog_analytics.daily LIMIT 1),
		(SELECT recorded_at FROM blog_analytics.play_events LIMIT 1)`)
	if err != nil {
		return fmt.Errorf("analytics schema unavailable: %w", err)
	}
	return nil
}

func (s *Store) Increment(ctx context.Context, day string, fields []string, playback string) error {
	return s.transaction(ctx, func(tx pgx.Tx) error {
		if playback != "" {
			tag, err := tx.Exec(ctx, `INSERT INTO blog_analytics.play_events (lease_digest)
				VALUES ($1) ON CONFLICT DO NOTHING`, playbackDigest(playback))
			if err != nil || tag.RowsAffected() == 0 {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO blog_analytics.totals(subject,count)
			SELECT subject,1 FROM unnest($1::text[]) AS subject ORDER BY subject
			ON CONFLICT (subject) DO UPDATE SET count=blog_analytics.totals.count+1`, fields); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO blog_analytics.daily(day,subject,count)
			SELECT $1::text::date,subject,1 FROM unnest($2::text[]) AS subject ORDER BY subject
			ON CONFLICT (day,subject) DO UPDATE SET count=blog_analytics.daily.count+1`, day, fields)
		return err
	})
}

func playbackDigest(lease string) []byte {
	digest := sha256.Sum256([]byte(lease))
	return digest[:]
}

func (s *Store) Snapshot(ctx context.Context, days [7]string) (map[string]analytics.Counter, error) {
	rows, err := s.pool.Query(ctx, `SELECT subject,0,count FROM blog_analytics.totals
		UNION ALL SELECT subject,day-$1::text::date+1,count FROM blog_analytics.daily
		WHERE day BETWEEN $1::text::date AND $2::text::date`, days[0], days[6])
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]analytics.Counter)
	for rows.Next() {
		var subject string
		var index int
		var count int64
		if err := rows.Scan(&subject, &index, &count); err != nil {
			return nil, err
		}
		bucket := out[subject]
		if index == 0 {
			bucket.Lifetime = count
		} else {
			bucket.Days[index-1] = count
		}
		out[subject] = bucket
	}
	return out, rows.Err()
}

func (s *Store) PruneAnalytics(ctx context.Context, now time.Time) error {
	_, err := s.pool.Exec(ctx, "DELETE FROM blog_analytics.play_events WHERE recorded_at < $1", now.Add(-48*time.Hour))
	return err
}

func (s *Store) AnalyticsArticles(ctx context.Context) ([]analytics.Item, error) {
	return s.analyticsItems(ctx, "SELECT note_key,note_title FROM public.notes")
}

func (s *Store) AnalyticsMusic(ctx context.Context) ([]analytics.Item, error) {
	return s.analyticsItems(ctx, "SELECT music_key,title FROM media.tracks")
}

func (s *Store) analyticsItems(ctx context.Context, query string) ([]analytics.Item, error) {
	rows, err := s.pool.Query(ctx, query)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	items := []analytics.Item{}
	for rows.Next() {
		var item analytics.Item
		if err := rows.Scan(&item.ID, &item.Title); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) ActivePlayback(ctx context.Context, lease string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `SELECT t.music_key FROM media.playback_leases l
		JOIN media.playback_sessions s ON s.session_id=l.session_id
		JOIN media.tracks t ON t.asset_id=l.asset_id AND t.authorization_epoch=l.authorization_epoch
		WHERE l.lease_id=$1::uuid AND NOT l.revoked AND NOT s.revoked AND t.enabled
		  AND l.expires_at>clock_timestamp() AND s.expires_at>clock_timestamp()`, lease).Scan(&id)
	return id, translate(err)
}
