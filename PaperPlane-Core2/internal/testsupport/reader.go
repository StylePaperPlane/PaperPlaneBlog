// Package testsupport provides isolated fixtures, never linked by the server.
package testsupport

import (
	"context"
	"github.com/alicebob/miniredis/v2"
	"paperplane/core2/internal/reader"
	"paperplane/core2/internal/readerstate"
	"testing"
)

func ReaderState(t testing.TB, p reader.Policy, secret []byte) (*readerstate.Store, *miniredis.Miniredis, string) {
	t.Helper()
	m := miniredis.RunT(t)
	url := "redis://" + m.Addr() + "/0"
	if e := readerstate.Initialize(context.Background(), url, reader.StateIdentity(secret, p), readerstate.Options{}); e != nil {
		t.Fatal(e)
	}
	s, e := readerstate.Open(context.Background(), url, reader.StateIdentity(secret, p), p, readerstate.Options{})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	return s, m, url
}
