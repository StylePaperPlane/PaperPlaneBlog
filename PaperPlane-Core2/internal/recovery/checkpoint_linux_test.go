package recovery

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func setup(t *testing.T) (*Checkpoint, *atomic.Value) {
	t.Helper()
	s, err := New(filepath.Join(t.TempDir(), "state.json"), "isolated-test-identity")
	if err != nil {
		t.Fatal(err)
	}
	remote := new(atomic.Value)
	if err = s.Create(context.Background(), func(token string) error { remote.Store(token); return nil }); err != nil {
		t.Fatal(err)
	}
	return s, remote
}

func TestConcurrentHandlesKeepOneHistory(t *testing.T) {
	s, remote := setup(t)
	peer, _ := New(s.path, s.identity)
	var wg sync.WaitGroup
	var calls atomic.Int64
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			store := []*Checkpoint{s, peer}[i%2]
			_, err := store.Do(context.Background(), true, func() (string, error) { return remote.Load().(string), nil }, func(_ context.Context, before, after string) (any, error) {
				if before != remote.Load().(string) {
					t.Error("concurrent history diverged")
				}
				calls.Add(1)
				remote.Store(after)
				return nil, nil
			})
			if err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if calls.Load() != 40 {
		t.Fatal(calls.Load())
	}
	r, err := s.load()
	if err != nil || r.Pending != "" || r.Committed != remote.Load().(string) {
		t.Fatal("checkpoint diverged", err)
	}
}

func TestLostReplyResolvesWithoutReplayingOperation(t *testing.T) {
	s, remote := setup(t)
	inspect := func() (string, error) { return remote.Load().(string), nil }
	_, err := s.Do(context.Background(), true, inspect, func(_ context.Context, _ string, after string) (any, error) {
		remote.Store(after)
		return nil, context.DeadlineExceeded
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	peer, _ := New(s.path, s.identity)
	_, err = peer.Do(context.Background(), false, inspect, func(_ context.Context, before, after string) (any, error) {
		if before != remote.Load().(string) || after != "" {
			t.Fatal("invalid read proof")
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := peer.load()
	if r.Pending != "" {
		t.Fatal("pending reply not resolved")
	}
}

func TestUnissuedOrMissingMutationStaysFenced(t *testing.T) {
	s, remote := setup(t)
	inspect := func() (string, error) { return remote.Load().(string), nil }
	_, _ = s.Do(context.Background(), true, inspect, func(context.Context, string, string) (any, error) { return nil, context.DeadlineExceeded })
	for i := 0; i < 2; i++ {
		peer, _ := New(s.path, s.identity)
		_, err := peer.Do(context.Background(), true, inspect, func(context.Context, string, string) (any, error) {
			t.Fatal("uncertain request replayed")
			return nil, nil
		})
		if !errors.Is(err, ErrUncertain) {
			t.Fatal(err)
		}
	}
}

func TestRollbackMissingAndDamagedEvidenceNeverReinitialize(t *testing.T) {
	for _, kind := range []string{"rollback", "missing", "damaged", "identity"} {
		t.Run(kind, func(t *testing.T) {
			s, remote := setup(t)
			switch kind {
			case "rollback":
				remote.Store(token())
			case "missing":
				if err := os.Remove(s.path); err != nil {
					t.Fatal(err)
				}
			case "damaged":
				if err := os.WriteFile(s.path, []byte("{truncated"), 0600); err != nil {
					t.Fatal(err)
				}
			case "identity":
				s.identity = "different-key"
			}
			_, err := s.Do(context.Background(), false, func() (string, error) { return remote.Load().(string), nil }, func(context.Context, string, string) (any, error) { t.Fatal("bad evidence admitted"); return nil, nil })
			if err == nil {
				t.Fatal("bad evidence accepted")
			}
		})
	}
}

func TestLockAcquisitionRespectsContext(t *testing.T) {
	s, _ := setup(t)
	unlock, err := lock(context.Background(), s.path+".lock")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err = lock(ctx, s.path+".lock")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestCancellationCannotInterruptAnIssuedCommit(t *testing.T) {
	s, remote := setup(t)
	ctx, cancel := context.WithCancel(context.Background())
	_, err := s.Do(ctx, true, func() (string, error) { return remote.Load().(string), nil }, func(critical context.Context, before, after string) (any, error) {
		cancel()
		if critical.Err() != nil {
			t.Fatal("issued commit inherited client cancellation")
		}
		remote.Store(after)
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := s.load()
	if r.Pending != "" || r.Committed != remote.Load().(string) {
		t.Fatal("cancellation stranded commit")
	}
}

func TestCanceledCallerNeverCreatesPendingIntent(t *testing.T) {
	s, _ := setup(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := s.Do(ctx, true, func() (string, error) { t.Fatal("canceled caller inspected state"); return "", nil }, func(context.Context, string, string) (any, error) {
		t.Fatal("canceled caller issued mutation")
		return nil, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	r, _ := s.load()
	if r.Pending != "" {
		t.Fatal("canceled caller wrote intent")
	}
}
