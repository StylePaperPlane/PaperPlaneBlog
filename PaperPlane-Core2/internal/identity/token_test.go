package identity

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTokensRejectOtherProtocolsAndExpiredClaims(t *testing.T) {
	tokens := NewTokens([]byte("random-test-key-for-core2-only-32bytes"), time.Hour)
	now := time.Unix(2000000000, 0)
	tokens.now = func() time.Time { return now }
	token := tokens.Issue(Account{Username: Digest("admin"), PasswordHash: "fixture-password-hash"})
	if !tokens.ValidateAuthorization("Bearer " + token) {
		t.Fatal("issued token rejected")
	}
	for _, header := range []string{token, "Bearer ", "Bearer " + token + "tampered", "Basic " + token} {
		if tokens.ValidateAuthorization(header) {
			t.Fatalf("accepted invalid authorization %q", header)
		}
	}
	parts := strings.Split(token, ".")
	raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var c claims
	_ = json.Unmarshal(raw, &c)
	c.Issuer = "java"
	body, _ := json.Marshal(c)
	data := parts[0] + "." + base64.RawURLEncoding.EncodeToString(body)
	if tokens.ValidateAuthorization("Bearer " + data + "." + tokens.sign(data)) {
		t.Fatal("foreign issuer accepted")
	}
	tokens.now = func() time.Time { return now.Add(time.Hour) }
	if tokens.ValidateAuthorization("Bearer " + token) {
		t.Fatal("expired token accepted")
	}
}
func TestConcurrentTokenIssuance(t *testing.T) {
	tokens := NewTokens([]byte("concurrent-test-key-for-core2-32-bytes"), time.Hour)
	var group sync.WaitGroup
	for range 40 {
		group.Go(func() {
			for range 20 {
				if !tokens.ValidateAuthorization("Bearer " + tokens.Issue(Account{Username: Digest("admin"), PasswordHash: "fixture-password-hash"})) {
					t.Error("concurrent token rejected")
				}
			}
		})
	}
	group.Wait()
}
