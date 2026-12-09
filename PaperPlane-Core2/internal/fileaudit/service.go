// Package fileaudit performs read-only reconciliation. Candidate means review,
// never permission to delete: drafts and external references can be unknown.
package fileaudit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"
)

const PageSize = 200
const MaxObjects = 100000
const Grace = 24 * time.Hour

type Object struct {
	Key      string
	Modified time.Time
}
type Registration struct {
	ID  int64
	URL string
}
type Inventory interface {
	Walk(context.Context, func([]Object) error) error
	Key(string) (string, bool)
	Exists(context.Context, string) (bool, error)
}
type References interface {
	ReferencedFiles(context.Context, []string) (map[string]bool, error)
	ImageRegistrations(context.Context, int64, int) ([]Registration, error)
}
type Exclusive interface {
	WithFileAuditLock(context.Context, func(context.Context) error) (bool, error)
}
type Report struct {
	Scanned, Recent, Candidates, Missing int
	CandidateSamples, MissingSamples     []string
	CompletedAt                          time.Time
}
type Service struct {
	references References
	inventory  Inventory
	exclusive  Exclusive
}

func New(r References, i Inventory, x Exclusive) *Service { return &Service{r, i, x} }
func sample(out *[]string, key string) {
	if len(*out) < 20 {
		h := sha256.Sum256([]byte(key))
		*out = append(*out, hex.EncodeToString(h[:8]))
	}
}

// Run holds one cross-instance database lock for the entire scan. Failed or
// truncated scans return no report, so partial evidence cannot imply an orphan.
func (s *Service) Run(ctx context.Context, now time.Time) (Report, bool, error) {
	var report Report
	acquired, e := s.exclusive.WithFileAuditLock(ctx, func(ctx context.Context) error {
		found := map[string]bool{}
		e := s.inventory.Walk(ctx, func(objects []Object) error {
			if e := ctx.Err(); e != nil {
				return e
			}
			if len(objects) > PageSize || len(found)+len(objects) > MaxObjects {
				return errors.New("file audit inventory limit")
			}
			keys := make([]string, 0, len(objects))
			for _, v := range objects {
				if found[v.Key] {
					return errors.New("duplicate inventory object")
				}
				found[v.Key] = true
				keys = append(keys, v.Key)
			}
			refs, e := s.references.ReferencedFiles(ctx, keys)
			if e != nil {
				return e
			}
			for _, v := range objects {
				report.Scanned++
				if v.Modified.IsZero() || now.Sub(v.Modified) < Grace {
					report.Recent++
					continue
				}
				if !refs[v.Key] {
					report.Candidates++
					sample(&report.CandidateSamples, v.Key)
				}
			}
			return nil
		})
		if e != nil {
			return e
		}
		cursor := int64(0)
		registered := 0
		for {
			rows, e := s.references.ImageRegistrations(ctx, cursor, PageSize)
			if e != nil {
				return e
			}
			if len(rows) > PageSize || registered+len(rows) > MaxObjects {
				return errors.New("file audit registration limit")
			}
			for _, v := range rows {
				if v.ID <= cursor {
					return errors.New("invalid registration cursor")
				}
				cursor = v.ID
				if k, owned := s.inventory.Key(v.URL); owned && !found[k] {
					// A registration may commit after this scan passed its file.
					exists, e := s.inventory.Exists(ctx, k)
					if e != nil {
						return e
					}
					if !exists {
						report.Missing++
						sample(&report.MissingSamples, k)
					}
				}
			}
			registered += len(rows)
			if len(rows) < PageSize {
				break
			}
		}
		report.CompletedAt = now
		return nil
	})
	if e != nil {
		return Report{}, acquired, e
	}
	return report, acquired, nil
}
