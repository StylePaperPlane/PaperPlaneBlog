package httpapi

import (
	"paperplane/core2/internal/contracts"
	"paperplane/core2/internal/domain"
	"paperplane/core2/internal/friends"
	"paperplane/core2/internal/images"
	"paperplane/core2/internal/settings"
	"paperplane/core2/internal/talks"
	"paperplane/core2/internal/taxonomy"
)

// mapList keeps empty HTTP collections as [] even when a repository returns nil.
func mapList[A, B any](values []A, convert func(A) B) []B {
	out := make([]B, 0, len(values))
	for _, value := range values {
		out = append(out, convert(value))
	}
	return out
}
func categoryView(v taxonomy.Category) contracts.Category {
	return contracts.Category{CategoryKey: v.CategoryKey, CategoryTitle: v.CategoryTitle, PathName: v.PathName, Introduce: v.Introduce, Icon: v.Icon, Color: v.Color, NoteCount: v.NoteCount}
}
func categoryCommand(v contracts.SaveCategoryRequest) taxonomy.Category {
	return taxonomy.Category{CategoryTitle: v.CategoryTitle, PathName: v.PathName, Introduce: v.Introduce, Icon: v.Icon, Color: v.Color}
}
func tagView(v taxonomy.Tag) contracts.Tag {
	return contracts.Tag{TagKey: v.TagKey, Title: v.Title, Level: v.Level, Color: v.Color, FatherTag: v.FatherTag}
}
func tagCommand(v contracts.CreateTagRequest, level int) (taxonomy.Tag, error) {
	if level == 1 && (v.TagKey != 0 || v.FatherTag != "") {
		return taxonomy.Tag{}, domain.Fail(domain.Invalid, "First-level tag keys are server-owned and have no parent")
	}
	return taxonomy.Tag{TagKey: v.TagKey, Title: v.Title, Color: v.Color, FatherTag: v.FatherTag}, nil
}
func talkView(v talks.Talk) contracts.Talk {
	return contracts.Talk{TalkKey: v.TalkKey, TalkTitle: v.TalkTitle, Content: v.Content, CreateTime: wireTime(v.CreateTime), UpdateTime: wireTime(v.UpdateTime)}
}
func friendView(v friends.Friend) contracts.Friend {
	return contracts.Friend{FriendKey: v.FriendKey, Status: v.Status, SiteName: v.SiteName, Avatar: v.Avatar, SiteURL: v.SiteURL, Description: v.Description}
}
func friendCommand(v contracts.CreateFriendRequest) friends.Friend {
	return friends.Friend{Status: v.Status, SiteName: v.SiteName, Avatar: v.Avatar, SiteURL: v.SiteURL, Description: v.Description}
}
func socialView(v settings.Social) contracts.Social {
	return contracts.Social{SocialGithub: v.SocialGithub, SocialEmail: v.SocialEmail, SocialBilibili: v.SocialBilibili, SocialQQ: v.SocialQQ, SocialNeteaseCloud: v.SocialNeteaseCloud}
}
func settingsView(v settings.Settings) contracts.Settings {
	return contracts.Settings{SiteSettings: contracts.SiteSettings{BlogTitle: v.BlogTitle, BlogAuthor: v.BlogAuthor, BlogDomain: v.BlogDomain, UserAccount: v.UserAccount, UserAvatar: v.UserAvatar, Social: socialView(v.Social)}, OpenAITokenConfigured: v.OpenAITokenConfigured, NeteaseCookiesConfigured: v.NeteaseCookiesConfigured, GithubTokenConfigured: v.GithubTokenConfigured}
}
func settingsCommand(v contracts.UpdateSettingsRequest) settings.Update {
	return settings.Update{Settings: settings.Settings{BlogTitle: v.BlogTitle, BlogAuthor: v.BlogAuthor, BlogDomain: v.BlogDomain, UserAccount: v.UserAccount, UserPassword: v.UserPassword, UserAvatar: v.UserAvatar, Social: settings.Social{SocialGithub: v.SocialGithub, SocialEmail: v.SocialEmail, SocialBilibili: v.SocialBilibili, SocialQQ: v.SocialQQ, SocialNeteaseCloud: v.SocialNeteaseCloud}}, Secrets: settings.SecretPatch{OpenAIToken: v.OpenAIToken, NeteaseCookies: v.NeteaseCookies, GithubToken: v.GithubToken}}
}
func imageView(v images.Image) contracts.Image {
	return contracts.Image{ImageKey: v.ImageKey, ImageURL: v.ImageURL, FolderName: v.FolderName}
}
func folderView(v images.Folder) contracts.ImageFolder {
	return contracts.ImageFolder{FolderKey: v.FolderKey, FolderName: v.FolderName, ImageCount: v.ImageCount}
}
