package turnstile

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"paperplane/core2/internal/domain"
	"strings"
	"time"
)

type Verifier struct {
	client                     *http.Client
	endpoint, secret, hostname string
}

func New(secret, hostname string) *Verifier {
	return NewEndpoint(secret, hostname, "https://challenges.cloudflare.com/turnstile/v0/siteverify", &http.Client{Timeout: 8 * time.Second})
}
func NewEndpoint(secret, hostname, endpoint string, client *http.Client) *Verifier {
	return &Verifier{client, endpoint, secret, hostname}
}
func (v *Verifier) Verify(ctx context.Context, token, ip string) error {
	return v.verify(ctx, token, ip, "admin_login", "")
}
func (v *Verifier) VerifySite(ctx context.Context, token, ip, challenge string) error {
	if challenge == "" {
		return domain.Fail(domain.Invalid, "Verification challenge required")
	}
	return v.verify(ctx, token, ip, "site_access", challenge)
}
func (v *Verifier) verify(ctx context.Context, token, ip, action, challenge string) error {
	if len(token) == 0 || len(token) > 2048 {
		return domain.Fail(domain.Invalid, "Complete the security verification")
	}
	form := url.Values{"secret": {v.secret}, "response": {token}}
	if ip != "" {
		form.Set("remoteip", ip)
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, v.endpoint, strings.NewReader(form.Encode()))
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, e := v.client.Do(req)
	if e != nil {
		return domain.Wrap(domain.Unavailable, "Verification service unavailable", e)
	}
	defer resp.Body.Close()
	var result struct {
		Success  bool     `json:"success"`
		Hostname string   `json:"hostname"`
		Action   string   `json:"action"`
		CData    string   `json:"cdata"`
		Errors   []string `json:"error-codes"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&result) != nil {
		return domain.Fail(domain.Unavailable, "Verification service unavailable")
	}
	for _, code := range result.Errors {
		if code == "internal-error" || code == "invalid-input-secret" || code == "missing-input-secret" {
			return domain.Fail(domain.Unavailable, "Verification service unavailable")
		}
	}
	if !result.Success || result.Hostname != v.hostname || result.Action != action || (challenge != "" && result.CData != challenge) {
		return domain.Fail(domain.Unauthorized, "Security verification rejected")
	}
	return nil
}
