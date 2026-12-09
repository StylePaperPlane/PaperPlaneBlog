package fileaudit

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"
)

type Runner struct {
	service  *Service
	log      *slog.Logger
	mu       sync.RWMutex
	report   Report
	failures uint64
}

func NewRunner(service *Service, log *slog.Logger) *Runner {
	return &Runner{service: service, log: log}
}

// Run must finish before its database and storage dependencies are closed.
func (r *Runner) Run(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 6 * time.Hour
	}
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			scan, cancel := context.WithTimeout(ctx, 15*time.Minute)
			report, acquired, e := r.service.Run(scan, time.Now().UTC())
			cancel()
			if ctx.Err() != nil {
				return
			}
			if e != nil {
				r.mu.Lock()
				r.failures++
				r.mu.Unlock()
				r.log.Warn("file audit failed; no complete report published")
			} else if acquired {
				r.mu.Lock()
				r.report = report
				r.mu.Unlock()
				r.log.Info("file audit complete", "scanned", report.Scanned, "recent", report.Recent, "orphanCandidates", report.Candidates, "missingRegistered", report.Missing, "candidateHashes", report.CandidateSamples, "missingHashes", report.MissingSamples)
			}
			timer.Reset(interval)
		}
	}
}
func (r *Runner) WriteMetrics(w io.Writer) error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	completed := int64(0)
	if !r.report.CompletedAt.IsZero() {
		completed = r.report.CompletedAt.Unix()
	}
	values := []struct {
		name  string
		value int64
		kind  string
	}{
		{"last_success_timestamp_seconds", completed, "gauge"}, {"scanned", int64(r.report.Scanned), "gauge"}, {"recent", int64(r.report.Recent), "gauge"}, {"orphan_candidates", int64(r.report.Candidates), "gauge"}, {"missing_registered", int64(r.report.Missing), "gauge"}, {"failures_total", int64(r.failures), "counter"},
	}
	for _, v := range values {
		if _, e := fmt.Fprintf(w, "# TYPE paperplane_file_audit_%s %s\npaperplane_file_audit_%s %d\n", v.name, v.kind, v.name, v.value); e != nil {
			return e
		}
	}
	return nil
}
