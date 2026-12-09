package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"paperplane/core2/internal/analytics"
	"paperplane/core2/internal/config"
	"paperplane/core2/internal/fileaudit"
	"paperplane/core2/internal/filestore"
	"paperplane/core2/internal/friends"
	"paperplane/core2/internal/httpapi"
	"paperplane/core2/internal/identity"
	"paperplane/core2/internal/images"
	"paperplane/core2/internal/notes"
	"paperplane/core2/internal/observe"
	"paperplane/core2/internal/postgres"
	"paperplane/core2/internal/reader"
	"paperplane/core2/internal/readerstate"
	"paperplane/core2/internal/settings"
	"paperplane/core2/internal/talks"
	"paperplane/core2/internal/taxonomy"
	"paperplane/core2/internal/turnstile"
	"time"
)

func Run(ctx context.Context, c config.Config, log *slog.Logger) error {
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	db, e := postgres.Open(startup, c.DatabaseURL, c.MaxConnections)
	if e != nil {
		return e
	}
	defer db.Close()
	if e = db.VerifySchema(startup); e != nil {
		return e
	}
	if e = db.VerifyAnalytics(startup); e != nil {
		return e
	}
	values, e := db.RuntimeConfig(startup)
	if e != nil {
		return fmt.Errorf("database runtime configuration unavailable")
	}
	mode := c.Storage
	if mode == "" {
		local, oss := values["local.enable"] == "true", values["ali.enable"] == "true"
		if local == oss {
			return fmt.Errorf("select exactly one image storage mode")
		}
		mode = "local"
		if oss {
			mode = "oss"
		}
	}
	var files interface {
		images.Storage
		fileaudit.Inventory
	}
	if mode == "local" {
		local, e := filestore.NewLocal(c.UploadRoot)
		if e != nil {
			return e
		}
		defer local.Close()
		files = local
	} else {
		files, e = filestore.NewOSS(values["ali.endpoint"], values["ali.bucket"], values["ali.accessKey"], values["ali.secretKey"], values["ali.uploadPath"])
		if e != nil {
			return e
		}
	}
	audit := fileaudit.NewRunner(fileaudit.New(db, files, db), log)
	auditCtx, stopAudit := context.WithCancel(ctx)
	auditDone := make(chan struct{})
	go func() { defer close(auditDone); audit.Run(auditCtx, c.FileAuditInterval) }()
	defer func() { stopAudit(); <-auditDone }()
	pruneDone := make(chan struct{})
	go func() {
		defer close(pruneDone)
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			pruneCtx, cancel := context.WithTimeout(auditCtx, 10*time.Second)
			if err := db.PruneAnalytics(pruneCtx, time.Now()); err != nil && auditCtx.Err() == nil {
				log.Warn("analytics receipt cleanup failed")
			}
			cancel()
			select {
			case <-auditCtx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	defer func() { stopAudit(); <-pruneDone }()
	tokens := identity.NewTokens(c.JWTSecret, c.JWTTTL)
	verification := turnstile.New(c.TurnstileSecret, c.TurnstileHostname)
	policy := reader.DefaultPolicy()
	state, e := readerstate.Open(startup, c.CrawlRedisURL, reader.StateIdentity(c.CrawlSecret, policy), policy, readerstate.Options{Durable: c.Environment == "production", CheckpointPath: c.CrawlCheckpointPath})
	if e != nil {
		return e
	}
	readers, e := reader.New(state, c.CrawlSecret, policy, verification)
	if e != nil {
		state.Close()
		return e
	}
	defer readers.Close()
	var musicCatalog analytics.MusicCatalog
	if c.AnalyticsMediaDatabaseURL != "" {
		media, err := postgres.OpenAnalyticsMedia(c.AnalyticsMediaDatabaseURL)
		if err != nil {
			return fmt.Errorf("analytics music catalog unavailable")
		}
		defer media.Close()
		musicCatalog = media
	}
	traffic := analytics.New(db, db, musicCatalog)
	metrics := observe.New()
	ready := func(ctx context.Context) error {
		if e := db.Ping(ctx); e != nil {
			metrics.DependencyFailure("database")
			return e
		}
		if e := readers.Ready(ctx); e != nil {
			metrics.DependencyFailure("reader_store")
			return e
		}
		return nil
	}
	poolStats := func() observe.PoolStats {
		v := db.PoolSnapshot()
		return observe.PoolStats{Total: v.Total, Acquired: v.Acquired, Idle: v.Idle, AcquireCount: v.AcquireCount, EmptyAcquireCount: v.EmptyAcquireCount, AcquireDuration: v.AcquireDuration}
	}
	handler := httpapi.New(httpapi.Dependencies{Config: c, StateMetrics: func(ctx context.Context, w io.Writer) error {
		if e := audit.WriteMetrics(w); e != nil {
			return e
		}
		return state.WriteMetrics(ctx, w)
	}, Metrics: metrics, PoolStats: poolStats, Reader: readers, Notes: notes.New(db), Taxonomy: taxonomy.New(db), Talks: talks.New(db), Friends: friends.New(db), Images: images.New(db, files, c.MaxUploadBytes), Identity: identity.New(db, verification, tokens), Settings: settings.New(db), Tokens: tokens, Ping: ready, Log: log, Analytics: traffic})
	srv := &http.Server{Addr: c.Bind, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 120 * time.Second, WriteTimeout: 120 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	log.Info("core2 started", "bind", c.Bind, "storage", mode)
	select {
	case e := <-done:
		if e == http.ErrServerClosed {
			return nil
		}
		return e
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}
