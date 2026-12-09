package httpapi

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"paperplane/core2/internal/contracts"
	"paperplane/core2/internal/observe"
	"time"
)

type responseTrace struct {
	http.ResponseWriter
	status, bytes int
	requestID     string
	route         func() string
}

func (w *responseTrace) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *responseTrace) WriteHeader(status int) {
	if status >= 100 && status < 200 {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
func (w *responseTrace) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = 200 // Preserve the underlying writer's automatic content sniffing.
	}
	n, e := w.ResponseWriter.Write(data)
	w.bytes += n
	return n, e
}
func (w *responseTrace) ReadFrom(r io.Reader) (int64, error) {
	if w.status == 0 {
		w.status = 200
	}
	var n int64
	var e error
	if target, ok := w.ResponseWriter.(io.ReaderFrom); ok {
		n, e = target.ReadFrom(r)
	} else {
		n, e = io.Copy(w.ResponseWriter, r)
	}
	w.bytes += int(n)
	return n, e
}
func (w *responseTrace) Flush() {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}
func (w *responseTrace) diagnostics() []any {
	return []any{"requestId", w.requestID, "route", w.route()}
}
func requestFields(w http.ResponseWriter) []any {
	if trace, ok := w.(interface{ diagnostics() []any }); ok {
		return trace.diagnostics()
	}
	return nil
}
func (s *Server) trace(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := make([]byte, 16)
		if _, e := rand.Read(id); e != nil {
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, "Request tracking unavailable", 503)
			return
		}
		correlation := hex.EncodeToString(id)
		tw := &responseTrace{ResponseWriter: w, requestID: correlation, route: func() string { return r.Pattern }}
		tw.Header().Set("X-Request-ID", correlation)
		started := time.Now()
		s.Metrics.Start()
		defer func() {
			aborted := false
			if failure := recover(); failure != nil {
				s.Log.Error("request panic", append(requestFields(tw), "stack", observe.Stack())...)
				if tw.status == 0 {
					tw.Header().Set("Content-Type", "application/json; charset=utf-8")
					tw.WriteHeader(500)
					_ = json.NewEncoder(tw).Encode(contracts.ErrorResponse{Code: 500, Message: "Internal service error", RequestID: correlation})
				} else {
					aborted = true
				}
			}
			status := tw.status
			if status == 0 {
				status = 200
			}
			if aborted {
				status = 500
			}
			duration := time.Since(started)
			s.Metrics.Finish(r.Method, r.Pattern, status, duration)
			s.Log.Info("http request", append(requestFields(tw), "status", status, "durationMs", duration.Milliseconds(), "bytes", tw.bytes)...)
			if aborted {
				panic(http.ErrAbortHandler)
			}
		}()
		next.ServeHTTP(tw, r)
	})
}
func (s *Server) metrics(w http.ResponseWriter, r *http.Request) {
	if len(s.Config.ServiceToken) < 32 || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-PaperPlane-Service-Token")), []byte(s.Config.ServiceToken)) != 1 {
		w.WriteHeader(401)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	p := observe.PoolStats{}
	if s.PoolStats != nil {
		p = s.PoolStats()
	}
	if s.StateMetrics != nil {
		if e := s.StateMetrics(r.Context(), w); e != nil {
			s.Metrics.DependencyFailure("reader_store")
			s.Log.Warn("reader capacity metrics unavailable", append(requestFields(w), observe.ErrorFields(e)...)...)
		}
	}
	if e := s.Metrics.WritePrometheus(w, p); e != nil {
		s.Log.Warn("metrics response failed", requestFields(w)...)
	}
}
