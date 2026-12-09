package settings

import (
	"context"
	"paperplane/core2/internal/identity"
	"testing"
)

type settingsRepo struct {
	value Settings
	patch SecretPatch
}

func (r *settingsRepo) GetSettings(context.Context) (Settings, error) { return r.value, nil }
func (r *settingsRepo) SaveSettings(_ context.Context, v Settings, _ *identity.Account, p SecretPatch) error {
	r.patch = p
	return nil
}
func TestSensitiveSettingsAreWriteOnlyAndUnspecifiedSecretsArePreserved(t *testing.T) {
	r := &settingsRepo{value: Settings{UserAccount: "admin", OpenAIToken: "private-openai", GithubToken: "private-github", NeteaseCookies: "private-cookie"}}
	s := New(r)
	v, e := s.Get(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if v.OpenAIToken != "" || v.GithubToken != "" || v.NeteaseCookies != "" || !v.OpenAITokenConfigured || !v.GithubTokenConfigured || !v.NeteaseCookiesConfigured {
		t.Fatal("secrets leaked or indicators wrong")
	}
	if e = s.Update(context.Background(), Update{Settings: Settings{UserAccount: "admin"}}); e != nil {
		t.Fatal(e)
	}
	if r.patch.OpenAIToken != nil || r.patch.GithubToken != nil || r.patch.NeteaseCookies != nil {
		t.Fatal("ordinary update clears secrets")
	}
	empty := ""
	if e = s.Update(context.Background(), Update{Settings: Settings{UserAccount: "admin"}, Secrets: SecretPatch{GithubToken: &empty}}); e != nil {
		t.Fatal(e)
	}
	if r.patch.GithubToken == nil || *r.patch.GithubToken != "" {
		t.Fatal("explicit secret removal lost")
	}
}
