package postgres

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"html"
	"net/url"
	"paperplane/core2/internal/fileaudit"
	"time"
)

// This dedicated connection is held until completion. Rollback/pool release is
// insufficient for session advisory locks; close on uncertain unlock instead.
func (s *Store) WithFileAuditLock(ctx context.Context, fn func(context.Context) error) (bool, error) {
	// A lock must not occupy the only pooled connection while the scan itself
	// waits for a query connection. One short-lived extra connection per worker
	// also releases the session lock on close, including error/cancellation paths.
	conn, e := pgx.ConnectConfig(ctx, s.pool.Config().ConnConfig.Copy())
	if e != nil {
		return false, e
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_ = conn.Close(cleanup)
	}()
	const lock = int64(0x505046494c454155)
	var acquired bool
	if e = conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", lock).Scan(&acquired); e != nil {
		return false, e
	}
	if !acquired {
		return false, nil
	}
	e = fn(ctx)
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	var unlocked bool
	unlockErr := conn.QueryRow(cleanup, "SELECT pg_advisory_unlock($1)", lock).Scan(&unlocked)
	if unlockErr != nil || !unlocked {
		_ = conn.Close(cleanup)
		return true, errors.Join(e, errors.New("file audit lock cleanup failed"))
	}
	return true, e
}

// Conservative substring matching includes Markdown/HTML/JSON bodies, absolute
// and relative URLs, draft notes and private content. False positives retain a
// file; they can never lead to deleting a referenced object. No secret columns.
func (s *Store) ReferencedFiles(ctx context.Context, keys []string) (map[string]bool, error) {
	encoded := make([]string, len(keys))
	escaped := make([]string, len(keys))
	for i, k := range keys {
		encoded[i] = url.PathEscape(k)
		escaped[i] = html.EscapeString(k)
	}
	rows, e := s.pool.Query(ctx, `WITH refs AS MATERIALIZED (
 SELECT image_url AS value FROM public.images
 UNION ALL SELECT note_content FROM public.notes
 UNION ALL SELECT cover FROM public.notes
 UNION ALL SELECT content FROM public.talks
 UNION ALL SELECT avatar FROM public.friends
 UNION ALL SELECT user_avatar FROM public.web_info
 UNION ALL SELECT icon FROM public.categories
 ) SELECT k FROM unnest($1::text[],$2::text[],$3::text[]) AS q(k,encoded,escaped)
 WHERE EXISTS(SELECT 1 FROM refs WHERE strpos(value,k)>0 OR strpos(lower(value),lower(encoded))>0 OR strpos(value,escaped)>0)`, keys, encoded, escaped)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var k string
		if e = rows.Scan(&k); e != nil {
			return nil, e
		}
		out[k] = true
	}
	return out, rows.Err()
}
func (s *Store) ImageRegistrations(ctx context.Context, after int64, limit int) ([]fileaudit.Registration, error) {
	rows, e := s.pool.Query(ctx, "SELECT image_key,image_url FROM public.images WHERE image_key>$1 ORDER BY image_key LIMIT $2", after, limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []fileaudit.Registration{}
	for rows.Next() {
		var v fileaudit.Registration
		if e = rows.Scan(&v.ID, &v.URL); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
