package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"paperplane/core2/internal/analytics"
	"paperplane/core2/internal/config"
	"paperplane/core2/internal/contracts"
	"paperplane/core2/internal/friends"
	"paperplane/core2/internal/identity"
	"paperplane/core2/internal/images"
	"paperplane/core2/internal/notes"
	"paperplane/core2/internal/observe"
	"paperplane/core2/internal/reader"
	"paperplane/core2/internal/settings"
	"paperplane/core2/internal/talks"
	"paperplane/core2/internal/taxonomy"
)

type Dependencies struct {
	Config       config.Config
	Notes        *notes.Service
	Taxonomy     *taxonomy.Service
	Talks        *talks.Service
	Friends      *friends.Service
	Images       *images.Service
	Identity     *identity.Service
	Settings     *settings.Service
	Tokens       *identity.Tokens
	Reader       *reader.Service
	Ping         func(context.Context) error
	Log          *slog.Logger
	Metrics      *observe.Registry
	PoolStats    func() observe.PoolStats
	StateMetrics func(context.Context, io.Writer) error
	Analytics    *analytics.Service
}
type Server struct {
	Dependencies
	loginSlots chan struct{}
}

func New(d Dependencies) http.Handler {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Metrics == nil {
		d.Metrics = observe.New()
	}
	s := &Server{d, make(chan struct{}, 8)}
	r := http.NewServeMux()
	route := func(pattern string, handler http.HandlerFunc) {
		s.Metrics.Register(pattern)
		r.HandleFunc(pattern, handler)
	}
	route("GET /health", s.health)
	route("POST /api/internal/auth/introspect", s.introspect)
	route("GET /api/internal/metrics", s.metrics)
	handlers := map[string]http.HandlerFunc{
		"recordAnalyticsVisit": s.analyticsVisit, "recordMusicPlay": s.analyticsPlay, "getAnalyticsReport": s.analyticsReport,
		"listNotes": s.noteList(false, false, false), "listTopNotes": s.noteList(false, true, false), "pageNotes": s.noteList(false, false, true), "findNote": s.noteFind(false), "searchNotes": s.noteSearch(false),
		"adminListNotes": s.noteList(true, false, false), "adminFindNote": s.noteFind(true), "adminSearchNotes": s.noteSearch(true), "createNote": s.noteCreate, "patchNote": s.noteUpdate, "deleteNotes": s.noteDelete,
		"login": s.login, "challengeAccess": s.siteAccess(false), "verifyAccess": s.siteAccess(true), "getProfile": s.profile, "getSocial": s.social,
		"listCategories": s.categoryList, "createCategory": s.categorySave(false), "saveCategory": s.categorySave(true), "deleteCategories": s.categoryDelete,
		"listTags": s.tagList, "createTag": s.tagCreate, "deleteTags": s.tagDelete,
		"listTalks": s.talkList, "createTalk": s.talkSave(false), "saveTalk": s.talkSave(true), "deleteTalk": s.talkDelete,
		"listFriends": s.friendList, "createFriend": s.friendCreate, "deleteFriends": s.friendDelete,
		"getSettings": s.settingsGet, "updateSettings": s.settingsUpdate,
		"listImages": s.imageList, "uploadImage": s.imageUpload, "deleteImages": s.imageDelete, "moveImages": s.imageMove,
		"listImageFolders": s.folderList, "createImageFolder": s.folderCreate, "downloadImage": s.download,
	}
	ops := contracts.Operations()
	if e := contracts.ValidateOperations(ops); e != nil {
		panic(e)
	}
	for _, op := range ops {
		handler, ok := handlers[op.ID]
		if !ok || handler == nil {
			panic("contract operation has no handler: " + op.ID)
		}
		switch op.Access {
		case contracts.AdminAccess:
			handler = s.authorize(handler).ServeHTTP
		case contracts.ReaderAccess:
			handler = s.protect(handler)
		}
		route(op.Method+" "+op.Path, handler)
		delete(handlers, op.ID)
	}
	if len(handlers) != 0 {
		panic("handler missing contract operation")
	}
	route("GET /uploads/{filename}", s.download)
	return s.middleware(s.trace(r))
}
