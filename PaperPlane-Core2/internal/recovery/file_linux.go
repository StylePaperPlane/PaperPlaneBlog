package recovery

import (
	"context"
	"errors"
	"golang.org/x/sys/unix"
	"os"
	"sync"
	"time"
)

// At most one waiter per process contends on flock. Channel waiters are queued
// rather than every request polling the kernel and starving permit cleanup.
type waiters struct {
	gate chan struct{}
	refs int
}

var queues = struct {
	sync.Mutex
	paths map[string]*waiters
}{paths: map[string]*waiters{}}

func localQueue(ctx context.Context, path string) (func(), error) {
	queues.Lock()
	q := queues.paths[path]
	if q == nil {
		q = &waiters{gate: make(chan struct{}, 1)}
		q.gate <- struct{}{}
		queues.paths[path] = q
	}
	q.refs++
	queues.Unlock()
	drop := func() {
		queues.Lock()
		q.refs--
		if q.refs == 0 {
			delete(queues.paths, path)
		}
		queues.Unlock()
	}
	select {
	case <-ctx.Done():
		drop()
		return nil, ctx.Err()
	case <-q.gate:
		return func() { q.gate <- struct{}{}; drop() }, nil
	}
}

func lock(ctx context.Context, path string) (func(), error) {
	leave, err := localQueue(ctx, path)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		leave()
		return nil, err
	}
	for {
		if err = ctx.Err(); err != nil {
			f.Close()
			leave()
			return nil, err
		}
		err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if err == nil {
			return func() { _ = unix.Flock(int(f.Fd()), unix.LOCK_UN); _ = f.Close(); leave() }, nil
		}
		if !errors.Is(err, unix.EWOULDBLOCK) && !errors.Is(err, unix.EAGAIN) {
			f.Close()
			leave()
			return nil, err
		}
		timer := time.NewTimer(time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			f.Close()
			leave()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func syncDirectory(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
