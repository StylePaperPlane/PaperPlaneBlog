package reader

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

var ErrUnavailable = errors.New("reader protection unavailable")

const PermitTTL = 30 * time.Second
const RequestTimeout = 20 * time.Second

type ChallengeState struct {
	ID, IP        string
	Expires       int64
	Attempts      int
	Reservation   string
	ReservedUntil int64
}
type State struct {
	Touched                        int64
	Rate, Control                  Bucket
	WindowAt                       int64
	NewReaders                     int
	Articles                       map[string]int64
	VerifiedUntil, SuspiciousUntil int64
	Challenge                      ChallengeState
}

// Store callbacks run against a snapshot and may be repeated on conflicts. They
// must have no network/external side effects. All scopes commit atomically.
type Store interface {
	Update(context.Context, []string, func([]*State, []bool, time.Time) error) error
	Acquire(context.Context, []string, []int, string) (bool, error)
	Release(context.Context, []string, string) error
	Time(context.Context) (time.Time, error)
	Ready(context.Context) error
	Close() error
}

func StateIdentity(secret []byte, p Policy) string {
	encoded, _ := json.Marshal(p)
	h := hmac.New(sha256.New, secret)
	h.Write([]byte("paperplane-reader-state-v2\x00"))
	h.Write(encoded)
	return hex.EncodeToString(h.Sum(nil))
}
func Unavailable(cause error) error { return fmt.Errorf("%w: %w", ErrUnavailable, cause) }
