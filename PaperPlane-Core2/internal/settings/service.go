package settings

import (
	"context"
	"golang.org/x/crypto/bcrypt"
	"paperplane/core2/internal/domain"
	"paperplane/core2/internal/identity"
	"strings"
)

type Profile struct {
	UserAvatar string
	BlogAuthor string
	BlogTitle  string
}
type Social struct {
	SocialGithub       string
	SocialEmail        string
	SocialBilibili     string
	SocialQQ           string
	SocialNeteaseCloud string
}
type Settings struct {
	BlogTitle    string
	BlogAuthor   string
	BlogDomain   string
	UserAccount  string
	UserPassword string
	UserAvatar   string
	Social
	OpenAIToken                                                            string
	NeteaseCookies                                                         string
	GithubToken                                                            string
	OpenAITokenConfigured, NeteaseCookiesConfigured, GithubTokenConfigured bool
}
type SecretPatch struct{ OpenAIToken, NeteaseCookies, GithubToken *string }
type Update struct {
	Settings
	Secrets SecretPatch
}
type Repository interface {
	GetSettings(context.Context) (Settings, error)
	SaveSettings(context.Context, Settings, *identity.Account, SecretPatch) error
}
type Service struct{ repo Repository }

func New(r Repository) *Service { return &Service{r} }
func NormalizeURL(v string) string {
	if strings.HasPrefix(v, "uploads/") {
		return "/" + v
	}
	return v
}
func (s *Service) Get(c context.Context) (Settings, error) {
	v, e := s.repo.GetSettings(c)
	v.UserPassword = ""
	v.OpenAITokenConfigured = v.OpenAIToken != ""
	v.NeteaseCookiesConfigured = v.NeteaseCookies != ""
	v.GithubTokenConfigured = v.GithubToken != ""
	v.OpenAIToken = ""
	v.NeteaseCookies = ""
	v.GithubToken = ""
	v.UserAvatar = NormalizeURL(v.UserAvatar)
	return v, e
}
func (s *Service) Profile(c context.Context) (Profile, error) {
	v, e := s.Get(c)
	return Profile{v.UserAvatar, v.BlogAuthor, v.BlogTitle}, e
}
func (s *Service) Social(c context.Context) (Social, error) { v, e := s.Get(c); return v.Social, e }
func (s *Service) Update(c context.Context, input Update) error {
	v := input.Settings
	for _, value := range []*string{input.Secrets.OpenAIToken, input.Secrets.NeteaseCookies, input.Secrets.GithubToken} {
		if value != nil && len([]rune(*value)) > 255 {
			return domain.Fail(domain.Invalid, "Secret exceeds database limit")
		}
	}
	for _, x := range []string{v.BlogTitle, v.BlogAuthor, v.BlogDomain, v.UserAccount, v.UserAvatar, v.OpenAIToken, v.NeteaseCookies, v.GithubToken, v.SocialGithub, v.SocialEmail, v.SocialBilibili, v.SocialQQ, v.SocialNeteaseCloud} {
		if len([]rune(x)) > 255 {
			return domain.Fail(domain.Invalid, "Settings value exceeds database limit")
		}
	}
	v.UserAccount = strings.TrimSpace(v.UserAccount)
	if v.UserAccount == "" {
		return domain.Fail(domain.Invalid, "Account name is required")
	}
	var account *identity.Account
	if v.UserPassword != "" {
		if len(v.UserPassword) > 72 || len(v.UserPassword) < 8 {
			return domain.Fail(domain.Invalid, "Password must contain 8..72 bytes")
		}
		h, e := bcrypt.GenerateFromPassword([]byte(v.UserPassword), 12)
		if e != nil {
			return e
		}
		account = &identity.Account{Username: identity.Digest(v.UserAccount), PasswordHash: string(h)}
	}
	v.UserPassword = ""
	v.UserAvatar = NormalizeURL(v.UserAvatar)
	v.SocialGithub = strings.TrimSpace(v.SocialGithub)
	v.SocialEmail = strings.TrimSpace(v.SocialEmail)
	v.SocialBilibili = strings.TrimSpace(v.SocialBilibili)
	v.SocialQQ = strings.TrimSpace(v.SocialQQ)
	v.SocialNeteaseCloud = strings.TrimSpace(v.SocialNeteaseCloud)
	return s.repo.SaveSettings(c, v, account, input.Secrets)
}
