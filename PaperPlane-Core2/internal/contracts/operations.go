package contracts

import (
	"fmt"
	"reflect"
)

// Operation is shared by the HTTP router and contract exporter.
type Access uint8

const (
	ReaderAccess Access = iota
	AdminAccess
	AnonymousAccess
)

type Operation struct {
	ID, Method, Path  string
	Access            Access
	Paged             bool
	Request, Response reflect.Type
	RequestMedia      string
	BinaryResponse    bool
	Query             []string
}

func articleOperations() []Operation {
	list, detail, empty := reflect.TypeFor[PagedEnvelope[NoteSummary]](), reflect.TypeFor[Envelope[NoteDetail]](), reflect.TypeFor[Envelope[any]]()
	search, create, patch, ids := reflect.TypeFor[SearchNotesRequest](), reflect.TypeFor[CreateNoteRequest](), reflect.TypeFor[PatchNoteRequest](), reflect.TypeFor[[]int64]()
	return []Operation{
		{ID: "listNotes", Method: "GET", Path: "/api/v2/notes", Paged: true, Response: list},
		{ID: "listTopNotes", Method: "GET", Path: "/api/v2/notes/top", Paged: true, Response: list},
		{ID: "pageNotes", Method: "GET", Path: "/api/v2/notes/page", Paged: true, Response: list},
		{ID: "findNote", Method: "GET", Path: "/api/v2/notes/{id}", Response: detail},
		{ID: "searchNotes", Method: "POST", Path: "/api/v2/notes/search", Request: search, Response: list},
		{ID: "adminListNotes", Method: "GET", Path: "/api/v2/admin/notes", Access: AdminAccess, Paged: true, Response: list},
		{ID: "adminFindNote", Method: "GET", Path: "/api/v2/admin/notes/{id}", Access: AdminAccess, Response: detail},
		{ID: "adminSearchNotes", Method: "POST", Path: "/api/v2/admin/notes/search", Access: AdminAccess, Request: search, Response: list},
		{ID: "createNote", Method: "POST", Path: "/api/v2/admin/notes", Access: AdminAccess, Request: create, Response: empty},
		{ID: "patchNote", Method: "PATCH", Path: "/api/v2/admin/notes/{id}", Access: AdminAccess, Request: patch, Response: empty},
		{ID: "deleteNotes", Method: "DELETE", Path: "/api/v2/admin/notes", Access: AdminAccess, Request: ids, Response: empty},
	}
}

func Operations() []Operation {
	empty := reflect.TypeFor[Envelope[any]]()
	ops := articleOperations()
	ops = append(ops,
		Operation{ID: "recordAnalyticsVisit", Method: "POST", Path: "/api/v2/analytics/visits", Response: empty},
		Operation{ID: "recordMusicPlay", Method: "POST", Path: "/api/v2/analytics/music-plays", Request: reflect.TypeFor[MusicPlayRequest](), Response: empty},
		Operation{ID: "getAnalyticsReport", Method: "GET", Path: "/api/v2/admin/analytics", Access: AdminAccess, Response: reflect.TypeFor[Envelope[AnalyticsReport]]()},
		Operation{ID: "login", Method: "POST", Path: "/api/v2/sessions", Access: AnonymousAccess, Request: reflect.TypeFor[LoginRequest](), Response: reflect.TypeFor[Envelope[string]]()},
		Operation{ID: "challengeAccess", Method: "POST", Path: "/api/v2/site-access/challenge", Access: AnonymousAccess, Request: reflect.TypeFor[ChallengeRequest](), Response: reflect.TypeFor[Envelope[AccessChallenge]]()},
		Operation{ID: "verifyAccess", Method: "POST", Path: "/api/v2/site-access/verify", Access: AnonymousAccess, Request: reflect.TypeFor[VerifyAccessRequest](), Response: reflect.TypeFor[Envelope[VerifiedAccess]]()},
		Operation{ID: "getProfile", Method: "GET", Path: "/api/v2/profile", Response: reflect.TypeFor[Envelope[Profile]]()},
		Operation{ID: "getSocial", Method: "GET", Path: "/api/v2/social", Response: reflect.TypeFor[Envelope[Social]]()},
		Operation{ID: "listCategories", Method: "GET", Path: "/api/v2/categories", Response: reflect.TypeFor[Envelope[[]Category]]()},
		Operation{ID: "createCategory", Method: "POST", Path: "/api/v2/admin/categories", Access: AdminAccess, Request: reflect.TypeFor[SaveCategoryRequest](), Response: empty},
		Operation{ID: "saveCategory", Method: "PATCH", Path: "/api/v2/admin/categories/{id}", Access: AdminAccess, Request: reflect.TypeFor[SaveCategoryRequest](), Response: empty},
		Operation{ID: "deleteCategories", Method: "DELETE", Path: "/api/v2/admin/categories", Access: AdminAccess, Request: reflect.TypeFor[[]int64](), Response: empty},
		Operation{ID: "listTags", Method: "GET", Path: "/api/v2/tags/{level}", Response: reflect.TypeFor[Envelope[[]Tag]]()},
		Operation{ID: "createTag", Method: "POST", Path: "/api/v2/admin/tags/{level}", Access: AdminAccess, Request: reflect.TypeFor[CreateTagRequest](), Response: empty},
		Operation{ID: "deleteTags", Method: "DELETE", Path: "/api/v2/admin/tags", Access: AdminAccess, Request: reflect.TypeFor[DeleteTagsRequest](), Response: empty},
		Operation{ID: "listTalks", Method: "GET", Path: "/api/v2/talks", Paged: true, Response: reflect.TypeFor[PagedEnvelope[Talk]]()},
		Operation{ID: "createTalk", Method: "POST", Path: "/api/v2/admin/talks", Access: AdminAccess, Request: reflect.TypeFor[SaveTalkRequest](), Response: empty},
		Operation{ID: "saveTalk", Method: "PATCH", Path: "/api/v2/admin/talks/{id}", Access: AdminAccess, Request: reflect.TypeFor[SaveTalkRequest](), Response: empty},
		Operation{ID: "deleteTalk", Method: "DELETE", Path: "/api/v2/admin/talks/{id}", Access: AdminAccess, Response: empty},
		Operation{ID: "listFriends", Method: "GET", Path: "/api/v2/friends", Response: reflect.TypeFor[Envelope[[]Friend]]()},
		Operation{ID: "createFriend", Method: "POST", Path: "/api/v2/admin/friends", Access: AdminAccess, Request: reflect.TypeFor[CreateFriendRequest](), Response: empty},
		Operation{ID: "deleteFriends", Method: "DELETE", Path: "/api/v2/admin/friends", Access: AdminAccess, Request: reflect.TypeFor[[]int64](), Response: empty},
		Operation{ID: "getSettings", Method: "GET", Path: "/api/v2/admin/settings", Access: AdminAccess, Response: reflect.TypeFor[Envelope[Settings]]()},
		Operation{ID: "updateSettings", Method: "PUT", Path: "/api/v2/admin/settings", Access: AdminAccess, Request: reflect.TypeFor[UpdateSettingsRequest](), Response: empty},
		Operation{ID: "listImages", Method: "GET", Path: "/api/v2/admin/images", Access: AdminAccess, Query: []string{"folderName"}, Response: reflect.TypeFor[Envelope[[]Image]]()},
		Operation{ID: "uploadImage", Method: "POST", Path: "/api/v2/admin/images", Access: AdminAccess, Request: reflect.TypeFor[UploadImageRequest](), RequestMedia: "multipart/form-data", Response: reflect.TypeFor[Envelope[string]]()},
		Operation{ID: "deleteImages", Method: "DELETE", Path: "/api/v2/admin/images", Access: AdminAccess, Request: reflect.TypeFor[[]string](), Response: empty},
		Operation{ID: "moveImages", Method: "PUT", Path: "/api/v2/admin/images/folder", Access: AdminAccess, Request: reflect.TypeFor[MoveImagesRequest](), Response: empty},
		Operation{ID: "listImageFolders", Method: "GET", Path: "/api/v2/admin/image-folders", Access: AdminAccess, Response: reflect.TypeFor[Envelope[[]ImageFolder]]()},
		Operation{ID: "createImageFolder", Method: "POST", Path: "/api/v2/admin/image-folders", Access: AdminAccess, Request: reflect.TypeFor[CreateFolderRequest](), Response: empty},
		Operation{ID: "downloadImage", Method: "GET", Path: "/api/v2/admin/files/{filename}", Access: AdminAccess, BinaryResponse: true},
	)
	return ops
}

func ValidateOperations(ops []Operation) error {
	ids, routes := map[string]bool{}, map[string]bool{}
	for _, op := range ops {
		key := op.Method + " " + op.Path
		if op.ID == "" || ids[op.ID] || routes[key] {
			return fmt.Errorf("duplicate or empty operation: %s", key)
		}
		if op.Access > AnonymousAccess || (op.Response == nil && !op.BinaryResponse) {
			return fmt.Errorf("invalid operation: %s", key)
		}
		ids[op.ID], routes[key] = true, true
	}
	return nil
}

func resourceTypes() map[string]reflect.Type {
	return map[string]reflect.Type{
		"MusicPlayRequest": reflect.TypeFor[MusicPlayRequest](),
		"AnalyticsCounts":  reflect.TypeFor[AnalyticsCounts](), "AnalyticsDay": reflect.TypeFor[AnalyticsDay](), "AnalyticsEntry": reflect.TypeFor[AnalyticsEntry](),
		"AnalyticsReport": reflect.TypeFor[AnalyticsReport](), "AnalyticsReportResponse": reflect.TypeFor[Envelope[AnalyticsReport]](),
		"Category": reflect.TypeFor[Category](), "SaveCategoryRequest": reflect.TypeFor[SaveCategoryRequest](), "CategoryListResponse": reflect.TypeFor[Envelope[[]Category]](),
		"Tag": reflect.TypeFor[Tag](), "CreateTagRequest": reflect.TypeFor[CreateTagRequest](), "DeleteTagsRequest": reflect.TypeFor[DeleteTagsRequest](), "TagListResponse": reflect.TypeFor[Envelope[[]Tag]](),
		"Talk": reflect.TypeFor[Talk](), "SaveTalkRequest": reflect.TypeFor[SaveTalkRequest](), "TalkListResponse": reflect.TypeFor[PagedEnvelope[Talk]](),
		"Friend": reflect.TypeFor[Friend](), "CreateFriendRequest": reflect.TypeFor[CreateFriendRequest](), "FriendListResponse": reflect.TypeFor[Envelope[[]Friend]](),
		"SiteSettings": reflect.TypeFor[SiteSettings](), "Profile": reflect.TypeFor[Profile](), "Social": reflect.TypeFor[Social](), "Settings": reflect.TypeFor[Settings](), "UpdateSettingsRequest": reflect.TypeFor[UpdateSettingsRequest](),
		"ProfileResponse": reflect.TypeFor[Envelope[Profile]](), "SocialResponse": reflect.TypeFor[Envelope[Social]](), "SettingsResponse": reflect.TypeFor[Envelope[Settings]](),
		"Image": reflect.TypeFor[Image](), "ImageFolder": reflect.TypeFor[ImageFolder](), "MoveImagesRequest": reflect.TypeFor[MoveImagesRequest](), "CreateFolderRequest": reflect.TypeFor[CreateFolderRequest](), "UploadImageRequest": reflect.TypeFor[UploadImageRequest](),
		"ImageListResponse": reflect.TypeFor[Envelope[[]Image]](), "ImageFolderListResponse": reflect.TypeFor[Envelope[[]ImageFolder]](), "StringResponse": reflect.TypeFor[Envelope[string]](),
		"LoginRequest": reflect.TypeFor[LoginRequest](), "ChallengeRequest": reflect.TypeFor[ChallengeRequest](), "AccessChallenge": reflect.TypeFor[AccessChallenge](), "VerifyAccessRequest": reflect.TypeFor[VerifyAccessRequest](), "VerifiedAccess": reflect.TypeFor[VerifiedAccess](),
		"AccessChallengeResponse": reflect.TypeFor[Envelope[AccessChallenge]](), "VerifiedAccessResponse": reflect.TypeFor[Envelope[VerifiedAccess]](),
	}
}
