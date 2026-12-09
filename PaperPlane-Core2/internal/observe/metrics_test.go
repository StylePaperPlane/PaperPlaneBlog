package observe

import (
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestConcurrentMetricsAreBoundedAndHistogramIsCumulative(t *testing.T) {
	r := New()
	r.Register("GET /api/v2/notes/{id}")
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.Start()
			r.Finish("GET", "GET /api/v2/notes/{id}", 200, 20*time.Millisecond)
			r.Denial("bulk_reading_detected")
		}()
	}
	wg.Wait()
	for i := 0; i < 100; i++ {
		r.Start()
		r.Finish("attacker-method", "/secret-query-"+strings.Repeat("x", i), 404, time.Millisecond)
		r.Denial("user-controlled-token")
	}
	var out strings.Builder
	if e := r.WritePrometheus(&out, PoolStats{Total: 10, Acquired: 2, Idle: 8, AcquireCount: 123, AcquireDuration: 2 * time.Second}); e != nil {
		t.Fatal(e)
	}
	text := out.String()
	for _, want := range []string{`paperplane_http_requests_total{method="GET",route="GET /api/v2/notes/{id}",status="200"} 100`, `le="0.01"} 0`, `le="0.025"} 100`, `paperplane_http_in_flight 0`, `paperplane_db_connections_acquired 2`, `reason="other"} 100`} {
		if !strings.Contains(text, want) {
			t.Fatal("missing metric", want)
		}
	}
	if strings.Contains(text, "secret-query") || strings.Contains(text, "user-controlled-token") || strings.Contains(text, "attacker-method") || len(r.requests) != 2 {
		t.Fatal("metric cardinality/privacy failure")
	}
}

type blockingWriter struct{ started, release chan struct{} }

func (w blockingWriter) Write(b []byte) (int, error) {
	close(w.started)
	<-w.release
	return len(b), nil
}
func TestSlowScraperCannotLockRequestAccounting(t *testing.T) {
	r := New()
	writer := blockingWriter{make(chan struct{}), make(chan struct{})}
	defer close(writer.release)
	go func() { _ = r.WritePrometheus(writer, PoolStats{}) }()
	<-writer.started
	done := make(chan struct{})
	go func() { r.Start(); r.Finish("GET", "", 404, time.Millisecond); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("slow metric writer blocked request completion")
	}
	if e := r.WritePrometheus(io.Discard, PoolStats{}); e != nil {
		t.Fatal(e)
	}
}
