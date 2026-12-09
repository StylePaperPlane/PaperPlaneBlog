package reader

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"paperplane/core2/internal/domain"
)

type Verifier interface {
	VerifySite(context.Context, string, string, string) error
}
type Service struct {
	state    Store
	secret   []byte
	policy   Policy
	verifier Verifier
}
type Challenge struct {
	ID        string
	ExpiresAt int64
}

func New(state Store, secret []byte, p Policy, v Verifier) (*Service, error) {
	if state == nil || len(secret) < 32 || v == nil {
		return nil, fmt.Errorf("reader protection configuration required")
	}
	if e := p.Validate(); e != nil {
		return nil, e
	}
	return &Service{state: state, secret: append([]byte(nil), secret...), policy: p, verifier: v}, nil
}
func (s *Service) Close() error                    { return s.state.Close() }
func (s *Service) Ready(ctx context.Context) error { return s.state.Ready(ctx) }
func (s *Service) digest(kind, value string) string {
	h := hmac.New(sha256.New, s.secret)
	h.Write([]byte(kind + "\x00" + value))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}
func randomID() (string, error) {
	b := make([]byte, 24)
	if _, e := rand.Read(b); e != nil {
		return "", ErrUnavailable
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// Identity accepts only authenticated cookie values; no client-selected identity.
func (s *Service) Identity(ctx context.Context, cookie string) (id, replacement string, err error) {
	now, e := s.state.Time(ctx)
	if e != nil {
		return "", "", e
	}
	parts := strings.Split(cookie, ".")
	if len(parts) == 4 && parts[0] == "v1" && len(parts[1]) == 32 {
		expiry, e := strconv.ParseInt(parts[2], 10, 64)
		body := strings.Join(parts[:3], ".")
		if e == nil && expiry > now.Unix() && expiry <= now.Add(s.policy.Retention).Unix()+5 && hmac.Equal([]byte(parts[3]), []byte(s.digest("cookie", body))) {
			return parts[1], "", nil
		}
	}
	id, e = randomID()
	if e != nil {
		return "", "", e
	}
	body := "v1." + id + "." + strconv.FormatInt(now.Add(s.policy.Retention).Unix(), 10)
	return id, body + "." + s.digest("cookie", body), nil
}
func (s *Service) keys(id, ip string) (string, string, error) {
	addr, e := netip.ParseAddr(ip)
	if e != nil || len(id) != 32 {
		return "", "", ErrUnavailable
	}
	addr = addr.Unmap()
	normalized := addr.String()
	if addr.Is6() {
		normalized = netip.PrefixFrom(addr, 64).Masked().String()
	}
	return "r:" + s.digest("reader", id), "i:" + s.digest("ip", normalized), nil
}
func (s *Service) acquire(ctx context.Context, a, b string) (func() error, Decision, error) {
	token, e := randomID()
	if e != nil {
		return nil, Decision{}, e
	}
	keys := []string{"all", a, b}
	ok, e := s.state.Acquire(ctx, keys, []int{s.policy.Concurrency, s.policy.ReaderConcurrency, s.policy.IPConcurrency}, token)
	if e != nil {
		return nil, Decision{}, e
	}
	if !ok {
		return nil, wait("reader_concurrency_limited", 2), nil
	}
	return func() error {
		cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		return s.state.Release(cleanup, keys, token)
	}, Decision{}, nil
}
func (s *Service) observeReader(rs []*State, fresh []bool, now time.Time) Decision {
	r, i := rs[0], rs[1]
	if i.WindowAt == 0 || now.Unix()-i.WindowAt >= int64(s.policy.Window.Seconds()) {
		i.WindowAt = now.Unix()
		i.NewReaders = 0
	}
	if fresh[0] {
		// Keep rotating-cookie floods from filling the entire private store.
		if i.NewReaders >= s.policy.NewReaders*10 {
			rs[0] = nil
			return wait("reader_creation_limited", int(i.WindowAt+int64(s.policy.Window.Seconds())-now.Unix()))
		}
		i.NewReaders++
		if i.NewReaders > s.policy.NewReaders {
			r.SuspiciousUntil = now.Add(s.policy.Window).Unix()
		}
	}
	return Decision{}
}

// Enter atomically evaluates and charges both scopes. release must be called once
// after the downstream read completes. article is empty for metadata requests.
func (s *Service) Enter(ctx context.Context, id, ip, article string) (release func() error, decision Decision, err error) {
	a, b, e := s.keys(id, ip)
	if e != nil {
		return nil, Decision{}, e
	}
	release, decision, e = s.acquire(ctx, a, b)
	if e != nil {
		return nil, Decision{}, e
	}
	if !decision.Allowed() {
		return nil, decision, nil
	}
	p := s.policy
	e = s.state.Update(ctx, []string{a, b}, func(rs []*State, fresh []bool, now time.Time) error {
		decision = Decision{}
		if decision = s.observeReader(rs, fresh, now); !decision.Allowed() {
			return nil
		}
		r, i := rs[0], rs[1]
		rate := max(r.Rate.take(now, p.ReaderBurst, p.ReaderPerSecond), i.Rate.take(now, p.IPBurst, p.IPPerSecond))
		_, readerHas := r.Articles[article]
		_, ipHas := i.Articles[article]
		newArticle := article != "" && (!readerHas || !ipHas)
		windowWait := int(p.Window.Seconds())
		for _, rs := range []*State{r, i} {
			for _, expiry := range rs.Articles {
				windowWait = min(windowWait, int(expiry-now.Unix()))
			}
		}
		// A duplicate from one scope must still respect the other scope's cap.
		rotations := 0
		if r.SuspiciousUntil > now.Unix() {
			rotations = p.NewReaders + 1
		}
		facts := Facts{RateWait: rate, ReaderArticles: len(r.Articles), IPArticles: len(i.Articles), NewArticle: newArticle, NewReaders: rotations, Verified: r.VerifiedUntil > now.Unix(), WindowWait: windowWait}
		if readerHas {
			facts.ReaderArticles = 0
		}
		if ipHas {
			facts.IPArticles = 0
		}
		decision = Evaluate(p, facts)
		if decision.Allowed() && article != "" {
			if !readerHas {
				r.Articles[article] = now.Add(p.Window).Unix()
			}
			if !ipHas {
				i.Articles[article] = now.Add(p.Window).Unix()
			}
		}
		return nil
	})
	if e != nil || !decision.Allowed() {
		if cleanup := release(); e == nil {
			e = cleanup
		}
		return nil, decision, e
	}
	return release, decision, nil
}

// enterControl bounds challenge/verify traffic independently from exhausted read
// budgets. The same IP budget survives rotating anonymous cookies.
func (s *Service) enterControl(ctx context.Context, id, ip string) (release func() error, decision Decision, err error) {
	a, b, e := s.keys(id, ip)
	if e != nil {
		return nil, Decision{}, e
	}
	release, decision, e = s.acquire(ctx, a, b)
	if e != nil {
		return nil, Decision{}, e
	}
	if !decision.Allowed() {
		return nil, decision, nil
	}
	err = s.state.Update(ctx, []string{a, b}, func(rs []*State, fresh []bool, now time.Time) error {
		decision = Decision{}
		if decision = s.observeReader(rs, fresh, now); !decision.Allowed() {
			return nil
		}
		r, i := rs[0], rs[1]
		seconds := max(r.Control.take(now, 6, 0.2), i.Control.take(now, 30, 0.5))
		if seconds > 0 {
			decision = wait("verification_rate_limited", seconds)
		}
		return nil
	})
	if err != nil || !decision.Allowed() {
		if cleanup := release(); e == nil {
			e = cleanup
		}
		return nil, decision, err
	}
	return
}

// Challenge is deliberately not charged against exhausted reading budgets. It
// has its own low request budget and cannot be used to reset reading counters.
func (s *Service) Challenge(ctx context.Context, id, ip string) (result Challenge, decision Decision, err error) {
	release, d, e := s.enterControl(ctx, id, ip)
	if e != nil || !d.Allowed() {
		return result, d, e
	}
	defer func() {
		if cleanup := release(); err == nil {
			err = cleanup
		}
	}()
	a, b, e := s.keys(id, ip)
	if e != nil {
		return result, decision, e
	}
	nonce, e := randomID()
	if e != nil {
		return result, decision, e
	}
	err = s.state.Update(ctx, []string{a, b}, func(rs []*State, _ []bool, clock time.Time) error {
		decision = Decision{}
		r := rs[0]
		now := clock.Unix()
		if r.Challenge.ID != "" && r.Challenge.Expires > now && r.Challenge.IP == b {
			result = Challenge{r.Challenge.ID, r.Challenge.Expires}
			return nil
		}
		// No more than one new challenge every five minutes per actor.
		if r.Challenge.Expires > now {
			decision = wait("verification_cooldown", int(r.Challenge.Expires-now))
			return nil
		}
		r.Challenge = ChallengeState{ID: nonce, IP: b, Expires: now + 300}
		result = Challenge{nonce, now + 300}
		return nil
	})
	return
}
func (s *Service) Verify(ctx context.Context, id, ip, nonce, token string) (decision Decision, err error) {
	release, d, e := s.enterControl(ctx, id, ip)
	if e != nil || !d.Allowed() {
		return d, e
	}
	defer func() {
		if cleanup := release(); err == nil {
			err = cleanup
		}
	}()
	a, b, e := s.keys(id, ip)
	if e != nil {
		return Decision{}, e
	}
	reservation, e := randomID()
	if e != nil {
		return Decision{}, e
	}
	providerKeys := []string{"verification"}
	allowed, e := s.state.Acquire(ctx, providerKeys, []int{8}, reservation)
	if e != nil {
		return Decision{}, e
	}
	if !allowed {
		return wait("verification_busy", 3), nil
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if e := s.state.Release(cleanup, providerKeys, reservation); err == nil {
			err = e
		}
	}()
	err = s.state.Update(ctx, []string{a}, func(rs []*State, _ []bool, now time.Time) error {
		decision = Decision{}
		c := &rs[0].Challenge
		if nonce == "" || c.ID != nonce || c.IP != b || c.Expires <= now.Unix() {
			decision = challenge("verification_expired")
			return nil
		}
		if c.Reservation != "" && c.ReservedUntil > now.UnixMilli() {
			decision = wait("verification_busy", 2)
			return nil
		}
		if c.Attempts >= 5 {
			decision = wait("verification_cooldown", int(c.Expires-now.Unix()))
			return nil
		}
		c.Attempts++
		c.Reservation = reservation
		c.ReservedUntil = now.Add(PermitTTL).UnixMilli()
		return nil
	})
	if err != nil || !decision.Allowed() {
		return
	}
	providerCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	providerError := s.verifier.VerifySite(providerCtx, token, ip, nonce)
	cancel()
	cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err = s.state.Update(cleanup, []string{a}, func(rs []*State, _ []bool, now time.Time) error {
		decision = Decision{}
		r := rs[0]
		c := &r.Challenge
		if c.ID != nonce || c.IP != b || c.Reservation != reservation || c.Expires <= now.Unix() || c.ReservedUntil <= now.UnixMilli() {
			decision = challenge("verification_expired")
			return nil
		}
		c.Reservation = ""
		c.ReservedUntil = 0
		if providerError != nil {
			var problem *domain.Error
			if errors.As(providerError, &problem) && problem.Kind == domain.Unavailable || errors.Is(providerError, context.Canceled) || errors.Is(providerError, context.DeadlineExceeded) {
				c.Attempts--
			}
			return nil
		}
		c.ID = ""
		r.VerifiedUntil = now.Add(s.policy.Window).Unix()
		return nil
	})
	if err == nil && providerError != nil {
		err = providerError
	}
	return
}
