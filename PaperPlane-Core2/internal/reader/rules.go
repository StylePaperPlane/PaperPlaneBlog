// Package reader owns anonymous reading budgets. It knows no HTTP or business database.
package reader

import (
	"fmt"
	"math"
	"time"
)

type Policy struct {
	ReaderBurst, IPBurst                                                          int
	ReaderPerSecond, IPPerSecond                                                  float64
	ReaderArticles, VerifiedArticles, IPChallengeArticles, IPArticles, NewReaders int
	ReaderConcurrency, IPConcurrency, Concurrency, MaxRecords                     int
	Window, Retention                                                             time.Duration
}

func DefaultPolicy() Policy {
	return Policy{ReaderBurst: 40, IPBurst: 160, ReaderPerSecond: 2, IPPerSecond: 8, ReaderArticles: 20, VerifiedArticles: 60, IPChallengeArticles: 180, IPArticles: 600, NewReaders: 30, ReaderConcurrency: 6, IPConcurrency: 16, Concurrency: 128, MaxRecords: 50000, Window: 10 * time.Minute, Retention: 24 * time.Hour}
}
func (p Policy) Validate() error {
	if p.ReaderBurst < 1 || p.IPBurst < p.ReaderBurst || p.ReaderPerSecond <= 0 || p.IPPerSecond < p.ReaderPerSecond || math.IsNaN(p.ReaderPerSecond) || math.IsNaN(p.IPPerSecond) || math.IsInf(p.ReaderPerSecond, 0) || math.IsInf(p.IPPerSecond, 0) || p.ReaderArticles < 1 || p.VerifiedArticles < p.ReaderArticles || p.IPChallengeArticles < p.VerifiedArticles || p.IPArticles < p.IPChallengeArticles || p.IPArticles > 1000 || p.NewReaders < 1 || p.ReaderConcurrency < 1 || p.IPConcurrency < p.ReaderConcurrency || p.Concurrency < p.IPConcurrency || p.MaxRecords < 2 || p.Window < time.Minute || p.Window > time.Hour || p.Retention < p.Window || p.Retention > 7*24*time.Hour {
		return fmt.Errorf("invalid reader protection policy")
	}
	return nil
}

type Decision struct {
	Reason               string
	RetryAfter           int
	VerificationRequired bool
}

func (d Decision) Allowed() bool { return d.Reason == "" }
func wait(reason string, seconds int) Decision {
	return Decision{Reason: reason, RetryAfter: max(1, seconds)}
}
func challenge(reason string) Decision { return Decision{Reason: reason, VerificationRequired: true} }

type Facts struct {
	RateWait                               int
	ReaderArticles, IPArticles, NewReaders int
	NewArticle                             bool
	Verified                               bool
	WindowWait                             int
}

// Evaluate is deterministic: denied reads never increase article budgets, and
// verification changes the threshold without clearing any counters.
func Evaluate(p Policy, f Facts) Decision {
	if f.RateWait > 0 {
		return wait("reader_rate_limited", f.RateWait)
	}
	if f.NewArticle && (f.IPArticles >= p.IPArticles || f.ReaderArticles >= p.VerifiedArticles) {
		return wait("article_budget_exhausted", f.WindowWait)
	}
	if !f.Verified {
		if f.NewReaders > p.NewReaders {
			return challenge("reader_rotation_detected")
		}
		if f.NewArticle && (f.ReaderArticles >= p.ReaderArticles || f.IPArticles >= p.IPChallengeArticles) {
			return challenge("bulk_reading_detected")
		}
	}
	return Decision{}
}

type Bucket struct {
	Tokens float64
	At     int64
}

func (b *Bucket) take(now time.Time, capacity int, refill float64) int {
	ms := now.UnixMilli()
	if b.At == 0 {
		b.Tokens = float64(capacity)
		b.At = ms
	}
	if ms > b.At {
		b.Tokens = math.Min(float64(capacity), b.Tokens+float64(ms-b.At)/1000*refill)
		b.At = ms
	}
	if b.Tokens < 1 {
		return max(1, int(math.Ceil((1-b.Tokens)/refill)))
	}
	b.Tokens--
	return 0
}
