package postgres

import (
	"context"
	"github.com/jackc/pgx/v5"
	"paperplane/core2/internal/domain"
	"paperplane/core2/internal/identity"
	"paperplane/core2/internal/settings"
)

func (s *Store) GetSettings(c context.Context) (settings.Settings, error) {
	var v settings.Settings
	e := s.pool.QueryRow(c, `SELECT coalesce(blog_title,''),coalesce(blog_author,''),coalesce(blog_domain,''),coalesce(user_account,''),coalesce(user_avatar,''),coalesce(social_github,''),coalesce(social_email,''),coalesce(social_bilibili,''),coalesce(social_qq,''),coalesce(social_netease_cloud,''),coalesce(openai_token,''),coalesce(netease_cookies,''),coalesce(github_token,'') FROM public.web_info WHERE id=1`).Scan(&v.BlogTitle, &v.BlogAuthor, &v.BlogDomain, &v.UserAccount, &v.UserAvatar, &v.SocialGithub, &v.SocialEmail, &v.SocialBilibili, &v.SocialQQ, &v.SocialNeteaseCloud, &v.OpenAIToken, &v.NeteaseCookies, &v.GithubToken)
	return v, translate(e)
}
func (s *Store) SaveSettings(c context.Context, v settings.Settings, account *identity.Account, secrets settings.SecretPatch) error {
	return s.transaction(c, func(tx pgx.Tx) error {
		var oldAccount string
		if e := tx.QueryRow(c, "SELECT coalesce(user_account,'') FROM public.web_info WHERE id=1 FOR UPDATE").Scan(&oldAccount); e != nil {
			return e
		}
		if account != nil || oldAccount != v.UserAccount {
			q := "UPDATE public.app_user SET username=$1 WHERE username=$2"
			args := []any{identity.Digest(v.UserAccount), identity.Digest(oldAccount)}
			if account != nil {
				q = "UPDATE public.app_user SET username=$1,password=$2 WHERE username=$3"
				args = []any{account.Username, account.PasswordHash, identity.Digest(oldAccount)}
			}
			tag, e := tx.Exec(c, q, args...)
			if e != nil {
				return e
			}
			if tag.RowsAffected() != 1 {
				return domain.Fail(domain.Conflict, "Configured account does not match the stored login account")
			}
		}
		tag, e := tx.Exec(c, `UPDATE public.web_info SET blog_title=$1,blog_author=$2,blog_domain=$3,user_account=$4,user_avatar=$5,social_github=$6,social_email=$7,social_bilibili=$8,social_qq=$9,social_netease_cloud=$10,openai_token=coalesce($11,openai_token),netease_cookies=coalesce($12,netease_cookies),github_token=coalesce($13,github_token) WHERE id=1`, v.BlogTitle, v.BlogAuthor, v.BlogDomain, v.UserAccount, v.UserAvatar, v.SocialGithub, v.SocialEmail, v.SocialBilibili, v.SocialQQ, v.SocialNeteaseCloud, secrets.OpenAIToken, secrets.NeteaseCookies, secrets.GithubToken)
		// user_password is neither read nor rewritten: existing contents remain untouched.
		return affected(tag, e)
	})
}
