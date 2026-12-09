package postgres

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"paperplane/core2/internal/identity"
)

func (s *Store) FindAccount(c context.Context, hash string) (identity.Account, error) {
	var v identity.Account
	e := s.pool.QueryRow(c, "SELECT username,password FROM public.app_user WHERE username=$1", hash).Scan(&v.Username, &v.PasswordHash)
	if errors.Is(e, pgx.ErrNoRows) {
		return v, nil
	}
	return v, e
}
