package identity

import (
	"context"
	"errors"
	"paperplane/core2/internal/domain"
	"testing"
	"time"
)

type accounts struct {
	account Account
	err     error
}

func (a *accounts) FindAccount(_ context.Context, username string) (Account, error) {
	if a.account.Username != username {
		return Account{}, a.err
	}
	return a.account, a.err
}
func TestAuthorizationRechecksCurrentCredentialStateAndFailsClosed(t *testing.T) {
	r := &accounts{account: Account{Username: Digest("admin"), PasswordHash: "stored-hash-v1"}}
	tokens := NewTokens([]byte("unit-credential-proof-key-32-random-bytes"), time.Hour)
	s := New(r, nil, tokens)
	header := "Bearer " + tokens.Issue(r.account)
	if e := s.Authorize(context.Background(), header); e != nil {
		t.Fatal(e)
	}
	r.account.PasswordHash = "stored-hash-v2"
	var problem *domain.Error
	if e := s.Authorize(context.Background(), header); !errors.As(e, &problem) || problem.Kind != domain.Unauthorized {
		t.Fatal("password change did not revoke old token", e)
	}
	fresh := "Bearer " + tokens.Issue(r.account)
	if e := s.Authorize(context.Background(), fresh); e != nil {
		t.Fatal(e)
	}
	r.err = errors.New("private database failure")
	if e := s.Authorize(context.Background(), fresh); !errors.As(e, &problem) || problem.Kind != domain.Unavailable {
		t.Fatal("storage outage did not fail closed", e)
	}
	r.err = nil
	r.account = Account{}
	if e := s.Authorize(context.Background(), fresh); !errors.As(e, &problem) || problem.Kind != domain.Unauthorized {
		t.Fatal("deleted account accepted", e)
	}
}
