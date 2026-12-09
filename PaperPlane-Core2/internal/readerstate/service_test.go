package readerstate_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"paperplane/core2/internal/domain"
	"paperplane/core2/internal/reader"
	"paperplane/core2/internal/readerstate"
	"paperplane/core2/internal/testsupport"
)

var secret = []byte("reader-test-key-independent-32-random-bytes")

type verifierFunc func(context.Context, string, string, string) error

func (f verifierFunc) VerifySite(c context.Context, t, ip, n string) error { return f(c, t, ip, n) }

var good = verifierFunc(func(context.Context, string, string, string) error { return nil })

type fixture struct {
	store  *readerstate.Store
	mini   *miniredis.Miniredis
	url    string
	policy reader.Policy
	now    time.Time
}

func setup(t *testing.T, p reader.Policy) (*fixture, *reader.Service) {
	s, m, url := testsupport.ReaderState(t, p, secret)
	f := &fixture{s, m, url, p, time.Now().UTC()}
	m.SetTime(f.now)
	return f, f.service(t, good)
}
func (f *fixture) service(t *testing.T, v reader.Verifier) *reader.Service {
	s, e := readerstate.Open(context.Background(), f.url, reader.StateIdentity(secret, f.policy), f.policy, readerstate.Options{})
	if e != nil {
		t.Fatal(e)
	}
	r, e := reader.New(s, secret, f.policy, v)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { r.Close() })
	return r
}
func (f *fixture) advance(d time.Duration) {
	f.now = f.now.Add(d)
	f.mini.SetTime(f.now)
	f.mini.FastForward(d)
}
func identity(t *testing.T, s *reader.Service) string {
	t.Helper()
	id, _, e := s.Identity(context.Background(), "")
	if e != nil {
		t.Fatal(e)
	}
	return id
}
func read(t *testing.T, s *reader.Service, id, ip, article string) reader.Decision {
	t.Helper()
	release, d, e := s.Enter(context.Background(), id, ip, article)
	if e != nil {
		t.Fatal(e)
	}
	if release != nil {
		if e = release(); e != nil {
			t.Fatal(e)
		}
	}
	return d
}
func TestBudgetsChallengeAndIdentityAreSharedAcrossInstances(t *testing.T) {
	f, a := setup(t, reader.DefaultPolicy())
	b := f.service(t, good)
	id, cookie, e := a.Identity(context.Background(), "")
	if e != nil {
		t.Fatal(e)
	}
	if other, _, e := b.Identity(context.Background(), cookie); e != nil || other != id {
		t.Fatal("cookie differs across nodes")
	}
	if forged, _, _ := b.Identity(context.Background(), cookie+"x"); forged == id {
		t.Fatal("forged identity accepted")
	}
	for i := 1; i <= 20; i++ {
		s := a
		if i%2 == 0 {
			s = b
		}
		if d := read(t, s, id, "192.0.2.1", fmt.Sprint(i)); !d.Allowed() {
			t.Fatal(d)
		}
		f.advance(time.Second)
	}
	if d := read(t, b, id, "192.0.2.2", "21"); !d.VerificationRequired {
		t.Fatal("node/IP switch reset budget", d)
	}
	c, d, e := a.Challenge(context.Background(), id, "192.0.2.1")
	if e != nil || !d.Allowed() {
		t.Fatal(d, e)
	}
	if d, e = b.Verify(context.Background(), id, "192.0.2.2", c.ID, "token"); e != nil || !d.VerificationRequired {
		t.Fatal("challenge crossed IP", d, e)
	}
	if d, e = b.Verify(context.Background(), id, "192.0.2.1", c.ID, "token"); e != nil || !d.Allowed() {
		t.Fatal(d, e)
	}
	if d, e = a.Verify(context.Background(), id, "192.0.2.1", c.ID, "token"); e != nil || !d.VerificationRequired {
		t.Fatal("challenge replay succeeded", d, e)
	}
	for i := 21; i <= 60; i++ {
		f.advance(time.Second)
		if d := read(t, a, id, "192.0.2.1", fmt.Sprint(i)); !d.Allowed() {
			t.Fatal(i, d)
		}
	}
	cold := f.service(t, good)
	if d := read(t, cold, id, "192.0.2.1", "61"); d.Reason != "article_budget_exhausted" {
		t.Fatal("rebuild cleared budget", d)
	}
	if d := read(t, b, id, "192.0.2.1", "1"); !d.Allowed() {
		t.Fatal("repeat article charged twice", d)
	}
	client := redis.NewClient(&redis.Options{Addr: f.mini.Addr()})
	defer client.Close()
	stored, e := client.HGetAll(context.Background(), readerstate.Prefix+"records").Result()
	if e != nil {
		t.Fatal(e)
	}
	for k, v := range stored {
		for _, raw := range []string{"192.0.2.1", cookie, "token"} {
			if strings.Contains(k+v, raw) {
				t.Fatal("private input persisted")
			}
		}
	}
	f.advance(11 * time.Minute)
	if d := read(t, cold, id, "192.0.2.1", "61"); !d.Allowed() {
		t.Fatal("expired window not recovered", d)
	}
}
func TestConcurrentGoClientsCannotMultiplyBudgetAcrossNodes(t *testing.T) {
	p := reader.DefaultPolicy()
	p.ReaderBurst = 1000
	p.IPBurst = 1000
	p.ReaderConcurrency = 128
	p.IPConcurrency = 128
	f, a := setup(t, p)
	b := f.service(t, good)
	id := identity(t, a)
	var wg sync.WaitGroup
	var allowed atomic.Int32
	// Pure-Go Lua interpreter runs under race instrumentation. The real Redis
	// test below supplies the unrestricted 100-way load.
	slots := make(chan struct{}, 4)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			s := a
			if i%2 == 0 {
				s = b
			}
			release, d, e := s.Enter(context.Background(), id, "192.0.2.1", fmt.Sprint(i))
			if e != nil {
				t.Error(e)
				return
			}
			if release != nil {
				allowed.Add(1)
				if e = release(); e != nil {
					t.Error(e)
				}
			} else if d.Allowed() {
				t.Error("allowed without permit")
			}
		}(i)
	}
	wg.Wait()
	if allowed.Load() != 20 {
		t.Fatal("shared budget mismatch", allowed.Load())
	}
}
func TestSharedConcurrencyExpiryAndLateRelease(t *testing.T) {
	p := reader.DefaultPolicy()
	p.ReaderConcurrency = 1
	p.IPConcurrency = 1
	p.Concurrency = 1
	f, a := setup(t, p)
	b := f.service(t, good)
	id := identity(t, a)
	first, d, e := a.Enter(context.Background(), id, "192.0.2.1", "")
	if e != nil || !d.Allowed() {
		t.Fatal(d, e)
	}
	if release, d, e := b.Enter(context.Background(), id, "192.0.2.1", ""); e != nil || release != nil || d.Reason != "reader_concurrency_limited" {
		t.Fatal("cross-node concurrency bypass", d, e)
	}
	f.advance(reader.PermitTTL + time.Second)
	second, d, e := b.Enter(context.Background(), id, "192.0.2.1", "")
	if e != nil || !d.Allowed() {
		t.Fatal("crashed lease not reclaimed", d, e)
	}
	if e = first(); e != nil {
		t.Fatal(e)
	}
	if e = first(); e != nil {
		t.Fatal(e)
	}
	if release, d, e := a.Enter(context.Background(), id, "192.0.2.1", ""); e != nil || release != nil || d.Allowed() {
		t.Fatal("late release removed another permit", d, e)
	}
	if e = second(); e != nil {
		t.Fatal(e)
	}
}
func TestConcurrentVerificationHasSingleReservationAndConsumption(t *testing.T) {
	f, a := setup(t, reader.DefaultPolicy())
	entered, proceed := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	v := verifierFunc(func(context.Context, string, string, string) error {
		calls.Add(1)
		close(entered)
		<-proceed
		return nil
	})
	b := f.service(t, v)
	id := identity(t, a)
	c, _, e := a.Challenge(context.Background(), id, "192.0.2.1")
	if e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() {
		d, e := b.Verify(context.Background(), id, "192.0.2.1", c.ID, "token")
		if e == nil && !d.Allowed() {
			e = fmt.Errorf("verify rejected: %s", d.Reason)
		}
		done <- e
	}()
	<-entered
	if d, e := a.Verify(context.Background(), id, "192.0.2.1", c.ID, "same-token"); e != nil || d.Reason != "verification_busy" {
		t.Fatal("parallel reservation admitted", d, e)
	}
	close(proceed)
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	if d, e := a.Verify(context.Background(), id, "192.0.2.1", c.ID, "token"); e != nil || !d.VerificationRequired {
		t.Fatal("cross-node replay admitted", d, e)
	}
	if calls.Load() != 1 {
		t.Fatal("duplicate provider invocation")
	}
}
func TestOutageDoesNotSpendAttemptsAndVerificationDoesNotResetRates(t *testing.T) {
	p := reader.DefaultPolicy()
	p.ReaderBurst = 2
	p.IPBurst = 3
	f, a := setup(t, p)
	id := identity(t, a)
	for i := 0; i < 2; i++ {
		if d := read(t, a, id, "192.0.2.1", ""); !d.Allowed() {
			t.Fatal(d)
		}
	}
	if d := read(t, a, identity(t, a), "192.0.2.1", ""); !d.Allowed() {
		t.Fatal(d)
	}
	if d := read(t, a, identity(t, a), "192.0.2.1", ""); d.Reason != "reader_rate_limited" {
		t.Fatal("rotating cookie cleared IP rate", d)
	}
	c, _, _ := a.Challenge(context.Background(), id, "192.0.2.1")
	if d, e := a.Verify(context.Background(), id, "192.0.2.1", c.ID, "token"); e != nil || !d.Allowed() {
		t.Fatal(d, e)
	}
	if d := read(t, a, id, "192.0.2.1", ""); d.Reason != "reader_rate_limited" {
		t.Fatal("verification cleared rate", d)
	}
	f.advance(11 * time.Minute)
	b := f.service(t, verifierFunc(func(context.Context, string, string, string) error {
		return domain.Fail(domain.Unavailable, "provider unavailable")
	}))
	c, _, _ = a.Challenge(context.Background(), id, "192.0.2.1")
	for i := 0; i < 6; i++ {
		f.advance(5 * time.Second)
		if _, e := b.Verify(context.Background(), id, "192.0.2.1", c.ID, "token"); e == nil {
			t.Fatal("outage allowed")
		}
	}
	f.advance(5 * time.Second)
	if d, e := a.Verify(context.Background(), id, "192.0.2.1", c.ID, "fresh"); e != nil || !d.Allowed() {
		t.Fatal("outage spent attempts", d, e)
	}
}
func TestMismatchMissingMetadataCorruptionCapacityAndClosedClientFailClosed(t *testing.T) {
	p := reader.DefaultPolicy()
	p.MaxRecords = 2
	f, a := setup(t, p)
	id := identity(t, a)
	read(t, a, id, "192.0.2.1", "")
	if release, _, e := a.Enter(context.Background(), identity(t, a), "192.0.2.1", ""); release != nil || !errors.Is(e, reader.ErrUnavailable) {
		t.Fatal("capacity evicted live budgets", e)
	}
	for _, fingerprint := range []string{reader.StateIdentity([]byte("different-reader-key-random-32bytes"), p), reader.StateIdentity(secret, reader.DefaultPolicy())} {
		if s, e := readerstate.Open(context.Background(), f.url, fingerprint, p, readerstate.Options{}); e == nil {
			s.Close()
			t.Fatal("mismatched node admitted")
		}
	}
	if e := readerstate.Initialize(context.Background(), f.url, reader.StateIdentity(secret, p), readerstate.Options{}); e == nil {
		t.Fatal("initializer overwrote live store")
	}
	f.mini.Del(readerstate.Prefix + "records")
	if release, _, e := a.Enter(context.Background(), id, "192.0.2.1", ""); release != nil || !errors.Is(e, reader.ErrUnavailable) {
		t.Fatal("state loss allowed", e)
	}
	f.mini.FlushAll()
	if s, e := readerstate.Open(context.Background(), f.url, reader.StateIdentity(secret, p), p, readerstate.Options{}); e == nil {
		s.Close()
		t.Fatal("lost state silently recreated")
	}
	if e := a.Ready(context.Background()); !errors.Is(e, reader.ErrUnavailable) {
		t.Fatal("ready despite loss", e)
	}
	a.Close()
	if _, _, e := a.Enter(context.Background(), id, "192.0.2.1", ""); !errors.Is(e, reader.ErrUnavailable) {
		t.Fatal("closed store allowed", e)
	}
}
func TestIPRotationPrefixAndAdmissionCapacityRemainShared(t *testing.T) {
	p := reader.DefaultPolicy()
	p.NewReaders = 1
	f, a := setup(t, p)
	b := f.service(t, good)
	original := identity(t, a)
	for i := 0; i < 10; i++ {
		id := original
		if i > 0 {
			id = identity(t, a)
		}
		read(t, a, id, "2001:db8::1", "")
		f.advance(time.Second)
	}
	for i := 0; i < 5; i++ {
		if d := read(t, b, identity(t, b), "2001:db8::abcd", ""); d.Reason != "reader_creation_limited" {
			t.Fatal("IPv6/node rotation bypassed cap", d)
		}
	}
	if d := read(t, b, original, "2001:db8::2", ""); !d.Allowed() {
		t.Fatal("existing actor blocked", d)
	}
	if n := f.mini.HGet(readerstate.Prefix+"meta", "count"); n != "11" {
		t.Fatal("rotations occupied state", n)
	}
	f.advance(25 * time.Hour)
	read(t, a, identity(t, a), "2001:db8::1", "")
	if n := f.mini.HGet(readerstate.Prefix+"meta", "count"); n != "2" {
		t.Fatal("TTL cleanup failed", n)
	}
}
