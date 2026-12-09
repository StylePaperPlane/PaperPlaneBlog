package postgres

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"paperplane/core2/internal/domain"
	"strings"
	"time"
)

type Store struct{ pool *pgxpool.Pool }

func Open(ctx context.Context, dsn string, max int32) (*Store, error) {
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil {
		return nil, fmt.Errorf("invalid database configuration: %w", e)
	}
	cfg.MaxConns = max
	cfg.MinConns = 0
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	cfg.ConnConfig.RuntimeParams["search_path"] = "public"
	cfg.ConnConfig.RuntimeParams["timezone"] = "Asia/Shanghai"
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "15000"
	p, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		return nil, fmt.Errorf("database pool initialization failed: %w", e)
	}
	if e = p.Ping(ctx); e != nil {
		p.Close()
		return nil, fmt.Errorf("database unavailable: %w", e)
	}
	return &Store{p}, nil
}
func (s *Store) Close()                       { s.pool.Close() }
func (s *Store) Ping(c context.Context) error { return s.pool.Ping(c) }

type PoolSnapshot struct {
	Total, Acquired, Idle           int32
	AcquireCount, EmptyAcquireCount int64
	AcquireDuration                 time.Duration
}

func (s *Store) PoolSnapshot() PoolSnapshot {
	v := s.pool.Stat()
	return PoolSnapshot{v.TotalConns(), v.AcquiredConns(), v.IdleConns(), v.AcquireCount(), v.EmptyAcquireCount(), v.AcquireDuration()}
}

// VerifySchema is deliberately read-only. Missing columns fail startup instead of being repaired.
func (s *Store) VerifySchema(c context.Context) error {
	required := map[string][]string{
		"notes":      {"note_key", "note_title", "note_content", "description", "cover", "note_category", "note_tags", "status", "create_time", "publish_time", "update_time", "is_top"},
		"categories": {"category_key", "category_title", "introduce", "icon", "color", "path_name"},
		"friends":    {"friend_key", "site_name", "avatar", "site_url", "description", "status"},
		"images":     {"image_key", "image_url", "folder_name"}, "image_folders": {"folder_key", "folder_name"},
		"tag_level_1": {"tag_key", "title", "level", "color"}, "tag_level_2": {"tag_key", "title", "level", "color", "father_tag"},
		"talks": {"talk_key", "talk_title", "content", "create_time", "update_time"}, "app_user": {"username", "password"},
		"web_info":   {"id", "blog_title", "blog_author", "blog_domain", "user_account", "user_password", "user_avatar", "social_github", "social_email", "social_bilibili", "social_qq", "social_netease_cloud", "openai_token", "netease_cookies", "github_token"},
		"sys_config": {"config_key", "config_value"}}
	for table, cols := range required {
		rows, e := s.pool.Query(c, "SELECT "+strings.Join(cols, ",")+" FROM public."+table+" LIMIT 0")
		if e != nil {
			return fmt.Errorf("existing schema does not satisfy %s: %w", table, e)
		}
		rows.Close()
	}
	return nil
}
func (s *Store) RuntimeConfig(c context.Context) (map[string]string, error) {
	rows, e := s.pool.Query(c, "SELECT config_key,coalesce(config_value,'') FROM public.sys_config WHERE config_key IN ('local.enable','ali.enable','ali.endpoint','ali.bucket','ali.accessKey','ali.secretKey','ali.uploadPath')")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var k, v string
		if e = rows.Scan(&k, &v); e != nil {
			return nil, e
		}
		m[k] = v
	}
	return m, rows.Err()
}
func translate(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.Fail(domain.Missing, "Record not found")
	}
	var p *pgconn.PgError
	if errors.As(e, &p) {
		switch p.Code {
		case "23505":
			return domain.Fail(domain.Conflict, "A record with this value already exists")
		case "23503":
			return domain.Fail(domain.Conflict, "Record is still referenced")
		case "23502", "23514", "22001", "22P02":
			return domain.Fail(domain.Invalid, "Invalid record value")
		}
	}
	return e
}
func affected(tag pgconn.CommandTag, e error) error {
	if e != nil {
		return translate(e)
	}
	if tag.RowsAffected() == 0 {
		return domain.Fail(domain.Missing, "Record not found")
	}
	return nil
}
func (s *Store) transaction(c context.Context, fn func(pgx.Tx) error) error {
	tx, e := s.pool.BeginTx(c, pgx.TxOptions{})
	if e != nil {
		return e
	}
	defer tx.Rollback(context.WithoutCancel(c))
	if e = fn(tx); e != nil {
		return translate(e)
	}
	return translate(tx.Commit(c))
}
