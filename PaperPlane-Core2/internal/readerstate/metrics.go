package readerstate

import (
	"context"
	"fmt"
	"io"
	"paperplane/core2/internal/reader"
	"strconv"
	"strings"
)

// WriteMetrics exposes aggregate capacity and cleanup backlog, never actor keys.
func (s *Store) WriteMetrics(ctx context.Context, w io.Writer) error {
	now, e := s.Time(ctx)
	available := 1
	if e != nil {
		available = 0
	}
	if _, writeErr := fmt.Fprintf(w, "# TYPE paperplane_reader_state_available gauge\npaperplane_reader_state_available %d\n", available); writeErr != nil {
		return writeErr
	}
	if _, writeErr := fmt.Fprintf(w, "# TYPE paperplane_reader_state_fenced gauge\npaperplane_reader_state_fenced %d\n", 1-available); writeErr != nil {
		return writeErr
	}
	if e != nil {
		return e
	}

	count, e := s.client.HLen(ctx, baseKeys[1]).Result()
	if e != nil {
		return reader.Unavailable(e)
	}
	expired, e := s.client.ZCount(ctx, baseKeys[2], "-inf", strconv.FormatInt(now.UnixMilli(), 10)).Result()
	if e != nil {
		return reader.Unavailable(e)
	}
	info, e := s.client.Info(ctx, "memory").Result()
	if e != nil {
		return reader.Unavailable(e)
	}
	values := map[string]int64{"records": count, "record_limit": int64(s.policy.MaxRecords), "expired_records": expired}
	for _, line := range strings.Split(info, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if ok && (key == "used_memory" || key == "maxmemory") {
			n, e := strconv.ParseInt(value, 10, 64)
			if e == nil {
				values[key+"_bytes"] = n
			}
		}
	}
	for _, key := range []string{"records", "record_limit", "expired_records", "used_memory_bytes", "maxmemory_bytes"} {
		if _, e = fmt.Fprintf(w, "# TYPE paperplane_reader_state_%s gauge\npaperplane_reader_state_%s %d\n", key, key, values[key]); e != nil {
			return e
		}
	}
	_, e = fmt.Fprintf(w, "# TYPE paperplane_reader_state_cas_retries_total counter\npaperplane_reader_state_cas_retries_total %d\n", s.retries.Load())
	return e
}
