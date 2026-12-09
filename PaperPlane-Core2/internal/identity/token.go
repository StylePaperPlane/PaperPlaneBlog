package identity

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
)

type Tokens struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}
type claims struct {
	Issuer     string `json:"iss"`
	Audience   string `json:"aud"`
	Subject    string `json:"sub"`
	Issued     int64  `json:"iat"`
	Expires    int64  `json:"exp"`
	ID         string `json:"jti"`
	Credential string `json:"cv"`
}

func NewTokens(secret []byte, ttl time.Duration) *Tokens {
	return &Tokens{append([]byte(nil), secret...), ttl, time.Now}
}
func (t *Tokens) sign(s string) string {
	m := hmac.New(sha256.New, t.secret)
	m.Write([]byte(s))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}
func (t *Tokens) Issue(account Account) string {
	now := t.now()
	id := make([]byte, 16)
	if _, e := rand.Read(id); e != nil {
		panic(e)
	}
	body, _ := json.Marshal(claims{Issuer: "paperplane-core2", Audience: "paperplane-admin", Subject: account.Username, Issued: now.Unix(), Expires: now.Add(t.ttl).Unix(), ID: base64.RawURLEncoding.EncodeToString(id), Credential: t.credential(account)})
	data := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9." + base64.RawURLEncoding.EncodeToString(body)
	return data + "." + t.sign(data)
}
func (t *Tokens) parseAuthorization(header string) (claims, bool) {
	if !strings.HasPrefix(header, "Bearer ") || len(header) > 4096 {
		return claims{}, false
	}
	parts := strings.Split(strings.TrimPrefix(header, "Bearer "), ".")
	if len(parts) != 3 {
		return claims{}, false
	}
	if !hmac.Equal([]byte(t.sign(parts[0]+"."+parts[1])), []byte(parts[2])) {
		return claims{}, false
	}
	var h struct {
		Alg  string `json:"alg"`
		Type string `json:"typ"`
	}
	b, e := base64.RawURLEncoding.DecodeString(parts[0])
	if e != nil || json.Unmarshal(b, &h) != nil || h.Alg != "HS256" || h.Type != "JWT" {
		return claims{}, false
	}
	var c claims
	b, e = base64.RawURLEncoding.DecodeString(parts[1])
	if e != nil || json.Unmarshal(b, &c) != nil {
		return claims{}, false
	}
	now := t.now().Unix()
	return c, c.Issuer == "paperplane-core2" && c.Audience == "paperplane-admin" && len(c.Subject) == 64 && c.Credential != "" && c.ID != "" && c.Issued <= now+30 && c.Expires > now && c.Expires > c.Issued && c.Expires-c.Issued <= int64(t.ttl/time.Second)
}

func (t *Tokens) credential(a Account) string {
	return t.sign("account-credential-v1\x00" + a.Username + "\x00" + a.PasswordHash)
}
func (t *Tokens) ValidateAuthorization(header string) bool {
	_, ok := t.parseAuthorization(header)
	return ok
}
