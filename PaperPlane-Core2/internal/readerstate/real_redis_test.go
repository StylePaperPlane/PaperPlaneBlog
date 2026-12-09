package readerstate_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/redis/go-redis/v9"
	"net/url"
	"os"
	"paperplane/core2/internal/reader"
	"paperplane/core2/internal/readerstate"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRealRedisConcurrentNodesAndPersistenceConfiguration(t *testing.T) {
	raw := os.Getenv("CORE2_TEST_REDIS_URL")
	if raw == "" {
		t.Skip("isolated real Redis not requested")
	}
	u, e := url.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	password, _ := u.User.Password()
	if password != "core2-isolated-redis-password-32bytes" || u.Path != "/0" || (u.Hostname() != "core2-redis" && u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") {
		t.Fatal("refusing non-isolated Redis")
	}
	p := reader.DefaultPolicy()
	p.ReaderBurst = 1000
	p.IPBurst = 1000
	p.ReaderConcurrency = 128
	p.IPConcurrency = 128
	ctx := context.Background()
	fingerprint := reader.StateIdentity(secret, p)
	storeOptions := readerstate.Options{Durable: true, CheckpointPath: filepath.Join(t.TempDir(), "state.json")}
	if e := readerstate.Initialize(ctx, raw, fingerprint, storeOptions); e != nil {
		t.Fatal(e)
	}
	services := make([]*reader.Service, 2)
	for i := range services {
		store, e := readerstate.Open(ctx, raw, fingerprint, p, storeOptions)
		if e != nil {
			t.Fatal(e)
		}
		services[i], e = reader.New(store, secret, p, good)
		if e != nil {
			t.Fatal(e)
		}
		defer services[i].Close()
	}
	id := identity(t, services[0])
	var allowed, denied atomic.Int32
	var wg sync.WaitGroup
	latencies := make([]time.Duration, 100)
	start := time.Now()
	for i := range latencies {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			started := time.Now()
			release, d, e := services[i%2].Enter(ctx, id, "192.0.2.1", fmt.Sprint(i))
			latencies[i] = time.Since(started)
			if e != nil {
				t.Error(e)
				return
			}
			if release != nil {
				allowed.Add(1)
				if e = release(); e != nil {
					t.Error(e)
				}
			} else if d.VerificationRequired {
				denied.Add(1)
			}
		}(i)
	}
	wg.Wait()
	duration := time.Since(start)
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	if allowed.Load() != 20 || denied.Load() != 80 {
		t.Fatal("multi-client budget mismatch", allowed.Load(), denied.Load())
	}
	options, _ := redis.ParseURL(raw)
	client := redis.NewClient(options)
	defer client.Close()
	info, e := client.Info(ctx, "memory").Result()
	if e != nil {
		t.Fatal(e)
	}
	var memory string
	for _, line := range splitLines(info) {
		if len(line) > 12 && line[:12] == "used_memory:" {
			memory = line[12:]
		}
	}
	// Seed only synthetic state in this password-guarded disposable Redis.
	baseline, e := client.HLen(ctx, readerstate.Prefix+"records").Result()
	if e != nil {
		t.Fatal(e)
	}
	rawState, _ := json.Marshal(reader.State{Touched: time.Now().Unix(), Articles: map[string]int64{}})
	for offset := int(baseline); offset < p.MaxRecords; offset += 1000 {
		fields := map[string]any{}
		members := []redis.Z{}
		for i := offset; i < min(offset+1000, p.MaxRecords); i++ {
			key := fmt.Sprintf("pressure:%d", i)
			fields[key] = string(rawState)
			members = append(members, redis.Z{Score: float64(time.Now().Add(p.Retention).UnixMilli()), Member: key})
		}
		if _, e = client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
			pipe.HSet(ctx, readerstate.Prefix+"records", fields)
			pipe.ZAdd(ctx, readerstate.Prefix+"expiry", members...)
			pipe.HIncrBy(ctx, readerstate.Prefix+"meta", "count", int64(len(fields)))
			return nil
		}); e != nil {
			t.Fatal(e)
		}
	}
	newID := identity(t, services[0])
	release, _, e := services[1].Enter(ctx, newID, "192.0.2.1", "")
	if release != nil || !errors.Is(e, reader.ErrUnavailable) {
		t.Fatal("capacity did not close admission", e)
	}
	if d := read(t, services[1], id, "192.0.2.1", ""); !d.Allowed() {
		t.Fatal("new actor capacity blocked existing actor", d)
	}
	expired := []redis.Z{}
	for i := int(baseline); i < int(baseline)+256; i++ {
		expired = append(expired, redis.Z{Score: float64(time.Now().Add(-time.Second).UnixMilli()), Member: fmt.Sprintf("pressure:%d", i)})
	}
	if e = client.ZAdd(ctx, readerstate.Prefix+"expiry", expired...).Err(); e != nil {
		t.Fatal(e)
	}
	if d := read(t, services[0], newID, "192.0.2.1", ""); !d.Allowed() {
		t.Fatal("expired cleanup did not recover admission", d)
	}
	t.Log("50,000-record capacity pressure: new actor rejected, existing budget retained, bounded expiry cleanup restores admission")
	t.Logf("Redis 8.8 / Go two independent clients / 100 concurrent same actor / allowed=%d challenged=%d / wall=%s p50=%s p95=%s p99=%s Redis used_memory=%s", allowed.Load(), denied.Load(), duration, latencies[49], latencies[94], latencies[98], memory)
	t.Run("rollback_is_fenced_across_reopened_nodes_without_timer", func(t *testing.T) {
		meta := readerstate.Prefix + "meta"
		committed, err := client.HGet(ctx, meta, "checkpoint").Result()
		if err != nil {
			t.Fatal(err)
		}
		if err = client.HSet(ctx, meta, "checkpoint", strings.Repeat("a", 64)).Err(); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ {
			peer, err := readerstate.Open(ctx, raw, fingerprint, p, storeOptions)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = peer.Time(ctx); !errors.Is(err, reader.ErrUnavailable) {
				t.Fatal("rollback admitted", err)
			}
			peer.Close()
		}
		// Restore the original exact token only inside this isolated corruption test.
		if err = client.HSet(ctx, meta, "checkpoint", committed).Err(); err != nil {
			t.Fatal(err)
		}
		peer, err := readerstate.Open(ctx, raw, fingerprint, p, storeOptions)
		if err != nil {
			t.Fatal(err)
		}
		defer peer.Close()
		if _, err = peer.Time(ctx); err != nil {
			t.Fatal("exact state did not recover", err)
		}
		if err = os.Remove(storeOptions.CheckpointPath); err != nil {
			t.Fatal(err)
		}
		if _, err = peer.Time(ctx); !errors.Is(err, reader.ErrUnavailable) {
			t.Fatal("missing witness admitted", err)
		}
	})
}
func splitLines(value string) []string {
	var out []string
	for len(value) > 0 {
		i := 0
		for i < len(value) && value[i] != '\n' {
			i++
		}
		out = append(out, value[:i])
		if i == len(value) {
			break
		}
		value = value[i+1:]
	}
	return out
}
