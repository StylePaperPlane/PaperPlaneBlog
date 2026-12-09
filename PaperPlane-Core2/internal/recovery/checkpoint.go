// Package recovery coordinates a single-host durable checkpoint. It owns no
// visitor data, Redis commands, HTTP decisions or business database connections.
package recovery

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

var (
	ErrMissing   = errors.New("checkpoint_missing")
	ErrInvalid   = errors.New("checkpoint_invalid")
	ErrMismatch  = errors.New("checkpoint_mismatch")
	ErrUncertain = errors.New("checkpoint_uncertain")
)

type record struct {
	Version   int    `json:"version"`
	Identity  string `json:"identity"`
	Committed string `json:"committed"`
	Pending   string `json:"pending,omitempty"`
}

type Checkpoint struct{ path, identity string }

func New(path, identity string) (*Checkpoint, error) {
	if !filepath.IsAbs(path) || identity == "" {
		return nil, ErrInvalid
	}
	return &Checkpoint{path: filepath.Clean(path), identity: identity}, nil
}

func token() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func validToken(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == 32
}

func (s *Checkpoint) load() (record, error) {
	f, err := os.Open(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return record{}, ErrMissing
	}
	if err != nil {
		return record{}, err
	}
	defer f.Close()
	var r record
	d := json.NewDecoder(io.LimitReader(f, 4097))
	d.DisallowUnknownFields()
	if err = d.Decode(&r); err != nil {
		return r, ErrInvalid
	}
	if err = d.Decode(new(any)); err != io.EOF {
		return r, ErrInvalid
	}
	if r.Version != 1 || r.Identity != s.identity ||
		(r.Committed != "" && !validToken(r.Committed)) ||
		(r.Pending != "" && !validToken(r.Pending)) ||
		(r.Committed == "" && r.Pending == "") ||
		(r.Pending != "" && r.Pending == r.Committed) {
		return r, ErrInvalid
	}
	return r, nil
}

func (s *Checkpoint) save(r record) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".checkpoint-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(name, s.path); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(s.path))
}

// Create is explicit and exclusive. A failed initialization is retained as a
// pending intent; neither startup nor a retry silently discards its evidence.
func (s *Checkpoint) Create(ctx context.Context, initialize func(string) error) error {
	unlock, err := lock(ctx, s.path+".lock")
	if err != nil {
		return err
	}
	defer unlock()
	if _, err = os.Lstat(s.path); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("checkpoint already exists or cannot be inspected")
	}
	r := record{Version: 1, Identity: s.identity, Pending: token()}
	if err = s.save(r); err != nil {
		return err
	}
	if err = initialize(r.Pending); err != nil {
		return err
	}
	r.Committed, r.Pending = r.Pending, ""
	return s.save(r)
}

// Do serializes all callers across processes. A remote mutation must atomically
// compare before and install after along with its data changes. Only a matching
// pending token can resolve an ambiguous result; requests are never replayed.
func (s *Checkpoint) Do(ctx context.Context, mutate bool, inspect func() (string, error), apply func(context.Context, string, string) (any, error)) (any, error) {
	unlock, err := lock(ctx, s.path+".lock")
	if err != nil {
		return nil, err
	}
	defer unlock()
	r, err := s.load()
	if err != nil {
		return nil, err
	}
	remote, err := inspect()
	if err != nil {
		return nil, err
	}
	if r.Pending != "" {
		if remote != r.Pending {
			return nil, ErrUncertain
		}
		r.Committed, r.Pending = r.Pending, ""
		if err = s.save(r); err != nil {
			return nil, err
		}
	}
	if remote != r.Committed {
		return nil, ErrMismatch
	}
	if !mutate {
		return apply(ctx, r.Committed, "")
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	// Once intent is durable, finish within a bounded critical section even if
	// the HTTP client disconnects. Cancellation before intent never writes it.
	critical, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	r.Pending = token()
	if err = s.save(r); err != nil {
		return nil, err
	}
	result, err := apply(critical, r.Committed, r.Pending)
	if err != nil {
		return nil, err
	}
	r.Committed, r.Pending = r.Pending, ""
	if err = s.save(r); err != nil {
		return nil, err
	}
	return result, nil
}
