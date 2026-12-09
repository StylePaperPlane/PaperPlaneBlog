package identity

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"golang.org/x/crypto/bcrypt"
	"paperplane/core2/internal/domain"
)

type Credentials struct {
	Username       string
	Password       string
	TurnstileToken string
}
type Account struct {
	Username     string
	PasswordHash string
}
type Repository interface {
	FindAccount(context.Context, string) (Account, error)
}
type Verifier interface {
	Verify(context.Context, string, string) error
}
type Service struct {
	repo      Repository
	verifier  Verifier
	tokens    *Tokens
	dummyHash []byte
}

func New(r Repository, v Verifier, t *Tokens) *Service {
	dummy, _ := bcrypt.GenerateFromPassword([]byte("constant dummy password"), 12)
	return &Service{r, v, t, dummy}
}
func Digest(v string) string { h := sha256.Sum256([]byte(v)); return hex.EncodeToString(h[:]) }
func (s *Service) Login(ctx context.Context, v Credentials, ip string) (string, error) {
	if len(v.Username) == 0 || len(v.Username) > 100 || len(v.Password) == 0 || len(v.Password) > 72 {
		return "", domain.Fail(domain.Invalid, "Invalid credentials format")
	}
	if e := s.verifier.Verify(ctx, v.TurnstileToken, ip); e != nil {
		return "", e
	}
	a, e := s.repo.FindAccount(ctx, Digest(v.Username))
	hash := []byte(a.PasswordHash)
	if e != nil {
		return "", e
	}
	if len(hash) == 0 {
		hash = s.dummyHash
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(v.Password)) != nil || a.Username == "" {
		return "", domain.Fail(domain.Unauthorized, "Login failed")
	}
	return s.tokens.Issue(a), nil
}

// Authorize checks current persisted credentials on every privileged request.
// No cached allow survives account deletion, rename or password changes.
func (s *Service) Authorize(ctx context.Context, header string) error {
	c, ok := s.tokens.parseAuthorization(header)
	if !ok {
		return domain.Fail(domain.Unauthorized, "Authentication required")
	}
	account, e := s.repo.FindAccount(ctx, c.Subject)
	if e != nil {
		return domain.Wrap(domain.Unavailable, "Account verification unavailable", e)
	}
	if account.Username != c.Subject || account.PasswordHash == "" || !hmac.Equal([]byte(c.Credential), []byte(s.tokens.credential(account))) {
		return domain.Fail(domain.Unauthorized, "Login credentials changed; sign in again")
	}
	return nil
}
