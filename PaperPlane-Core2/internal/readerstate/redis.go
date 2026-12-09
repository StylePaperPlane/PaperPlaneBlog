// Package readerstate implements shared persistence, never risk or auth rules.
package readerstate

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"paperplane/core2/internal/reader"
	"paperplane/core2/internal/recovery"
	"paperplane/core2/internal/redisconn"
	"strings"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

//go:embed scripts/*.lua
var sources embed.FS

const Prefix = "paperplane:{reader}:"

var baseKeys = []string{Prefix + "meta", Prefix + "records", Prefix + "expiry"}

type Store struct {
	retries                            atomic.Uint64
	client                             *redis.Client
	identity                           string
	policy                             reader.Policy
	durable                            bool
	ha                                 bool
	checkpoint                         *recovery.Checkpoint
	snapshot, commit, acquire, release *redis.Script
}

var _ reader.Store = (*Store)(nil)

type Options struct {
	Durable        bool
	CheckpointPath string
}

func Open(ctx context.Context, rawURL, identity string, p reader.Policy, options Options) (*Store, error) {
	durable := options.Durable
	c, e := redisconn.New(rawURL)
	if e != nil {
		return nil, e
	}
	if durable {
		identity += ":checkpoint-v1"
	}
	s := &Store{client: c, identity: identity, policy: p, durable: durable, ha: redisconn.Sentinel(rawURL)}
	if durable {
		s.checkpoint, e = recovery.New(options.CheckpointPath, identity)
		if e != nil {
			c.Close()
			return nil, e
		}
	}
	guard, _ := sources.ReadFile("scripts/guard.lua")
	script := func(name string) *redis.Script {
		body, _ := sources.ReadFile("scripts/" + name + ".lua")
		return redis.NewScript(s.wrap(string(guard) + "\n" + string(body)))
	}
	s.snapshot = script("snapshot")
	s.commit = script("commit")
	s.acquire = script("acquire")
	s.release = script("release")
	if e = s.verifyStructure(ctx); e != nil {
		c.Close()
		return nil, e
	}
	return s, nil
}

// Initialize is an explicit operator action and refuses any nonempty Redis.
// Application startup and requests never recreate missing state metadata.
func Initialize(ctx context.Context, rawURL, identity string, options Options) error {
	durable := options.Durable
	c, e := redisconn.New(rawURL)
	if e != nil {
		return e
	}
	defer c.Close()
	if durable {
		identity += ":checkpoint-v1"
	}
	if durable {
		if e = checkDurability(ctx, c, redisconn.Sentinel(rawURL)); e != nil {
			return e
		}
	}
	initialize := func(token string) error {
		return c.Eval(ctx, `if redis.call('DBSIZE')~=0 then return redis.error_reply('STATE_NOT_EMPTY') end redis.call('HSET',KEYS[1],'identity',ARGV[1],'count',0,'checkpoint',ARGV[2]) return 1`, []string{baseKeys[0]}, identity, token).Err()
	}
	if durable {
		// A nonempty Redis is never adopted, including after a failed initialization.
		if size, err := c.DBSize(ctx).Result(); err != nil || size != 0 {
			return reader.Unavailable(errors.New("dedicated Redis must be empty"))
		}
		checkpoint, err := recovery.New(options.CheckpointPath, identity)
		if err != nil {
			return err
		}
		e = checkpoint.Create(ctx, initialize)
	} else {
		e = initialize("")
	}
	if e != nil {
		return reader.Unavailable(e)
	}
	return nil
}
func checkDurability(ctx context.Context, c *redis.Client, ha bool) error {
	requirements := map[string]string{"appendonly": "yes", "appendfsync": "always", "aof-load-truncated": "no", "maxmemory-policy": "noeviction"}
	if ha {
		requirements["min-replicas-to-write"] = "1"
		requirements["min-replicas-max-lag"] = "1"
	}
	checks := map[string]*redis.MapStringStringCmd{}
	var persistence *redis.StringCmd
	_, pipelineErr := c.Pipelined(ctx, func(pipe redis.Pipeliner) error {
		for key := range requirements {
			checks[key] = pipe.ConfigGet(ctx, key)
		}
		persistence = pipe.Info(ctx, "persistence")
		return nil
	})
	if pipelineErr != nil {
		return reader.Unavailable(errors.New("reader Redis durability unavailable"))
	}
	for key, want := range requirements {
		got, e := checks[key].Result()
		if e != nil || got[key] != want {
			return reader.Unavailable(errors.New("reader Redis durability configuration rejected"))
		}
	}
	info, e := persistence.Result()
	if e != nil || !strings.Contains(info, "aof_last_write_status:ok") {
		return reader.Unavailable(errors.New("reader Redis persistence unhealthy"))
	}
	return nil
}

// Startup may expose diagnostics while fenced. Requests and readiness require
// the shared checkpoint; reopening never initializes or adopts state.
func (s *Store) verifyStructure(ctx context.Context) error {
	if e := s.client.Eval(ctx, `if redis.call('HGET',KEYS[1],'identity')~=ARGV[1] then return redis.error_reply('STATE_IDENTITY') end return 1`, baseKeys, s.identity).Err(); e != nil {
		return reader.Unavailable(e)
	}
	if s.durable {
		checkpoint, e := s.client.HGet(ctx, baseKeys[0], "checkpoint").Result()
		if e != nil || len(checkpoint) != 64 {
			return reader.Unavailable(errors.New("checkpoint metadata required"))
		}
	}

	if s.durable {
		return checkDurability(ctx, s.client, s.ha)
	}
	return nil
}
func (s *Store) Ready(ctx context.Context) error {
	if _, e := s.Time(ctx); e != nil {
		return e
	}
	if s.durable {
		return checkDurability(ctx, s.client, s.ha)
	}
	return nil
}

func (s *Store) Time(ctx context.Context) (time.Time, error) {
	guard, _ := sources.ReadFile("scripts/guard.lua")
	ms, e := s.run(ctx, false, redis.NewScript(s.wrap(string(guard)+"\nreturn now")), baseKeys, s.identity).Int64()
	if e != nil {
		return time.Time{}, reader.Unavailable(e)
	}
	return time.UnixMilli(ms), nil
}
func (s *Store) Close() error { return s.client.Close() }
func (s *Store) Update(ctx context.Context, ids []string, fn func([]*reader.State, []bool, time.Time) error) error {
	if !s.durable {
		return s.update(ctx, ids, fn, func(ctx context.Context, script *redis.Script, args ...any) *redis.Cmd {
			return script.Run(ctx, s.client, baseKeys, args...)
		})
	}
	result, err := s.checkpoint.Do(ctx, true, func() (string, error) { return s.inspect(ctx) }, func(operationCtx context.Context, before, after string) (any, error) {
		committed := false
		updateErr := s.update(operationCtx, ids, fn, func(ctx context.Context, script *redis.Script, args ...any) *redis.Cmd {
			next := ""
			if script == s.commit {
				next = after
				committed = true
			}
			call := append(append([]any{}, args...), before, next)
			cmd := script.Run(ctx, s.client, baseKeys, call...)
			if script == s.commit && cmd.Err() == nil {
				if accepted, e := cmd.Int(); e != nil || accepted != 1 {
					cmd.SetErr(errors.New("state commit contention"))
				}
			}
			return cmd
		})
		if committed {
			return nil, updateErr
		}
		// Validation/callback errors happen before mutation. Commit the intent as
		// a no-op, preserving the original error without stranding a healthy store.
		guard, _ := sources.ReadFile("scripts/guard.lua")
		if err := redis.NewScript(s.wrap(string(guard)+"\nreturn 1")).Run(operationCtx, s.client, baseKeys, s.identity, before, after).Err(); err != nil {
			return nil, err
		}
		return updateErr, nil
	})
	if err != nil {
		return reader.Unavailable(err)
	}
	if result != nil {
		return result.(error)
	}
	return nil
}

type updateRunner func(context.Context, *redis.Script, ...any) *redis.Cmd

func (s *Store) update(ctx context.Context, ids []string, fn func([]*reader.State, []bool, time.Time) error, run updateRunner) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	args := []any{s.identity}
	for _, id := range ids {
		args = append(args, id)
	}
	for retry := 0; retry < 128; retry++ {
		values, e := run(ctx, s.snapshot, args...).Slice()
		if e != nil {
			return reader.Unavailable(e)
		}
		if len(values) != len(ids)+1 {
			return reader.Unavailable(errors.New("invalid state snapshot"))
		}
		ms, ok := values[0].(int64)
		if !ok {
			return reader.Unavailable(errors.New("invalid state clock"))
		}
		now := time.UnixMilli(ms)
		states := make([]*reader.State, len(ids))
		fresh := make([]bool, len(ids))
		for i := range ids {
			raw, ok := values[i+1].(string)
			if !ok || len(raw) > 64<<10 {
				return reader.Unavailable(errors.New("invalid state record"))
			}
			v := &reader.State{}
			if raw != "" {
				if e = json.Unmarshal([]byte(raw), v); e != nil {
					return reader.Unavailable(e)
				}
			}
			fresh[i] = raw == "" || v.Touched < now.Add(-s.policy.Retention).Unix()
			if fresh[i] {
				v = &reader.State{}
			}
			v.Touched = now.Unix()
			if v.Articles == nil {
				v.Articles = map[string]int64{}
			}
			for id, expiry := range v.Articles {
				if expiry <= now.Unix() {
					delete(v.Articles, id)
				}
			}
			states[i] = v
		}
		if e = fn(states, fresh, now); e != nil {
			return e
		}
		commit := []any{s.identity, s.policy.MaxRecords, s.policy.Retention.Milliseconds(), ms}
		for i, id := range ids {
			raw := []byte("")
			if states[i] != nil {
				raw, e = json.Marshal(states[i])
				if e != nil || len(raw) > 64<<10 {
					return reader.Unavailable(errors.New("state record too large"))
				}
			}
			commit = append(commit, id, values[i+1], string(raw))
		}
		accepted, e := run(ctx, s.commit, commit...).Int()
		if e != nil {
			return reader.Unavailable(e)
		}
		if accepted == 1 {
			return nil
		}
		s.retries.Add(1)
		if retry > 3 {
			timer := time.NewTimer(time.Duration(1+retry%5) * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return reader.Unavailable(ctx.Err())
			case <-timer.C:
			}
		}
	}
	return reader.Unavailable(errors.New("state contention limit"))
}
func (s *Store) Acquire(ctx context.Context, scopes []string, limits []int, token string) (bool, error) {
	if len(scopes) != len(limits) {
		return false, reader.Unavailable(errors.New("invalid permit limits"))
	}
	keys := append([]string{}, baseKeys...)
	args := []any{s.identity, token, reader.PermitTTL.Milliseconds()}
	for i, key := range scopes {
		keys = append(keys, Prefix+"permit:"+key)
		args = append(args, limits[i])
	}
	result, e := s.run(ctx, true, s.acquire, keys, args...).Int()
	if e != nil {
		return false, reader.Unavailable(fmt.Errorf("permit acquire: %w", e))
	}
	return result == 1, nil
}
func (s *Store) Release(ctx context.Context, scopes []string, token string) error {
	keys := append([]string{}, baseKeys...)
	for _, key := range scopes {
		keys = append(keys, Prefix+"permit:"+key)
	}
	if e := s.run(ctx, true, s.release, keys, s.identity, token).Err(); e != nil {
		return reader.Unavailable(fmt.Errorf("permit release: %w", e))
	}
	return nil
}

// wrap advances the checkpoint on error replies too: Redis Lua has no rollback.
func (s *Store) wrap(body string) string {
	if !s.durable {
		return body
	}
	return `local after=table.remove(ARGV)
local before=table.remove(ARGV)
if redis.call('HGET',KEYS[1],'checkpoint')~=before then return redis.error_reply('STATE_CHECKPOINT_CHANGED') end
local function operation()
` + body + `
end
local ok,result=pcall(operation)
if after~='' then redis.call('HSET',KEYS[1],'checkpoint',after) end
if not ok then return redis.error_reply('STATE_OPERATION_FAILED') end
return result`
}
func (s *Store) run(ctx context.Context, mutate bool, script *redis.Script, keys []string, args ...any) *redis.Cmd {
	if !s.durable {
		return script.Run(ctx, s.client, keys, args...)
	}
	result, err := s.checkpoint.Do(ctx, mutate, func() (string, error) {
		return s.inspect(ctx)
	}, func(operationCtx context.Context, before, after string) (any, error) {
		call := append(append([]any{}, args...), before, after)
		return script.Run(operationCtx, s.client, keys, call...).Result()
	})
	cmd := redis.NewCmd(ctx)
	cmd.SetVal(result)
	cmd.SetErr(err)
	return cmd
}

func (s *Store) inspect(ctx context.Context) (string, error) {
	if err := checkDurability(ctx, s.client, s.ha); err != nil {
		return "", err
	}
	guard, _ := sources.ReadFile("scripts/guard.lua")
	return s.client.Eval(ctx, string(guard)+"\nreturn redis.call('HGET',KEYS[1],'checkpoint')", baseKeys, s.identity).Text()
}
