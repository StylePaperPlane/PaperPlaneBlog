package observe

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var bounds = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

type sample struct {
	Count   uint64
	Sum     float64
	Buckets []uint64
}
type key struct {
	Method, Route string
	Status        int
}
type PoolStats struct {
	Total, Acquired, Idle           int32
	AcquireCount, EmptyAcquireCount int64
	AcquireDuration                 time.Duration
}
type Registry struct {
	mu           sync.Mutex
	routes       map[string]bool
	requests     map[key]*sample
	denials      map[string]uint64
	dependencies map[string]uint64
	active       atomic.Int64
}

func New() *Registry {
	return &Registry{routes: map[string]bool{}, requests: map[key]*sample{}, denials: map[string]uint64{}, dependencies: map[string]uint64{}}
}

// Route labels must be registered templates from the router, never raw paths.
func (r *Registry) Register(pattern string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.routes) >= 128 {
		panic("too many observed route templates")
	}
	r.routes[pattern] = true
}
func (r *Registry) Start() { r.active.Add(1) }
func (r *Registry) Finish(method, route string, status int, duration time.Duration) {
	r.active.Add(-1)
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.routes[route] {
		route = "unmatched"
	}
	switch method {
	case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS":
	default:
		method = "OTHER"
	}
	if status < 100 || status > 599 {
		status = 500
	}
	k := key{method, route, status}
	s := r.requests[k]
	if s == nil {
		s = &sample{Buckets: make([]uint64, len(bounds))}
		r.requests[k] = s
	}
	seconds := duration.Seconds()
	s.Count++
	s.Sum += seconds
	for i, limit := range bounds {
		if seconds <= limit {
			s.Buckets[i]++
		}
	}
}
func (r *Registry) Denial(reason string) {
	// An explicit allow-list keeps input-controlled cardinality out of metrics.
	switch reason {
	case "reader_rate_limited", "reader_concurrency_limited", "article_budget_exhausted", "reader_rotation_detected", "bulk_reading_detected", "reader_creation_limited", "verification_cooldown", "verification_rate_limited", "verification_busy", "verification_expired", "verification_rejected", "reader_protection_unavailable", "cross_site_read_denied":
	default:
		reason = "other"
	}
	r.mu.Lock()
	r.denials[reason]++
	r.mu.Unlock()
}
func (r *Registry) DependencyFailure(name string) {
	if name != "reader_store" && name != "database" && name != "turnstile" {
		name = "other"
	}
	r.mu.Lock()
	r.dependencies[name]++
	r.mu.Unlock()
}
func label(value string) string { return strconv.Quote(value) }
func (r *Registry) WritePrometheus(w io.Writer, p PoolStats) error {
	r.mu.Lock()
	var b strings.Builder
	b.WriteString("# HELP paperplane_http_requests_total Completed HTTP requests.\n# TYPE paperplane_http_requests_total counter\n")
	keys := make([]key, 0, len(r.requests))
	for k := range r.requests {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b key) int { return strings.Compare(fmt.Sprint(a), fmt.Sprint(b)) })
	for _, k := range keys {
		s := r.requests[k]
		fmt.Fprintf(&b, "paperplane_http_requests_total{method=%s,route=%s,status=%s} %d\n", label(k.Method), label(k.Route), label(strconv.Itoa(k.Status)), s.Count)
	}
	b.WriteString("# HELP paperplane_http_request_duration_seconds HTTP handling latency.\n# TYPE paperplane_http_request_duration_seconds histogram\n")
	for _, k := range keys {
		s := r.requests[k]
		labels := fmt.Sprintf("method=%s,route=%s,status=%s", label(k.Method), label(k.Route), label(strconv.Itoa(k.Status)))
		for i, v := range bounds {
			fmt.Fprintf(&b, "paperplane_http_request_duration_seconds_bucket{%s,le=%s} %d\n", labels, label(strconv.FormatFloat(v, 'g', -1, 64)), s.Buckets[i])
		}
		fmt.Fprintf(&b, "paperplane_http_request_duration_seconds_bucket{%s,le=\"+Inf\"} %d\npaperplane_http_request_duration_seconds_sum{%s} %g\npaperplane_http_request_duration_seconds_count{%s} %d\n", labels, s.Count, labels, s.Sum, labels, s.Count)
	}
	fmt.Fprintf(&b, "# TYPE paperplane_http_in_flight gauge\npaperplane_http_in_flight %d\n", r.active.Load())
	b.WriteString("# TYPE paperplane_reader_denials_total counter\n")
	for _, name := range sortedKeys(r.denials) {
		fmt.Fprintf(&b, "paperplane_reader_denials_total{reason=%s} %d\n", label(name), r.denials[name])
	}
	b.WriteString("# TYPE paperplane_dependency_failures_total counter\n")
	for _, name := range sortedKeys(r.dependencies) {
		fmt.Fprintf(&b, "paperplane_dependency_failures_total{dependency=%s} %d\n", label(name), r.dependencies[name])
	}
	for _, g := range []struct {
		name  string
		value int32
	}{{"total", p.Total}, {"acquired", p.Acquired}, {"idle", p.Idle}} {
		fmt.Fprintf(&b, "# TYPE paperplane_db_connections_%s gauge\npaperplane_db_connections_%s %d\n", g.name, g.name, g.value)
	}
	fmt.Fprintf(&b, "# TYPE paperplane_db_acquires_total counter\npaperplane_db_acquires_total %d\n# TYPE paperplane_db_empty_acquires_total counter\npaperplane_db_empty_acquires_total %d\n# TYPE paperplane_db_acquire_duration_seconds_total counter\npaperplane_db_acquire_duration_seconds_total %g\n", p.AcquireCount, p.EmptyAcquireCount, p.AcquireDuration.Seconds())
	text := b.String()
	r.mu.Unlock()
	_, e := io.WriteString(w, text)
	return e
}
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
