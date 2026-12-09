package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"paperplane/core2/internal/config"
	"paperplane/core2/internal/contracts"
	"paperplane/core2/internal/domain"
	"paperplane/core2/internal/friends"
	"paperplane/core2/internal/identity"
	"paperplane/core2/internal/settings"
	"paperplane/core2/internal/talks"
	"paperplane/core2/internal/taxonomy"
	"strings"
	"testing"
	"time"
)

func TestResourceCommandsRejectServerOwnedFields(t *testing.T) {
	check := func(value any, e error) {
		t.Helper()
		if e == nil {
			t.Fatalf("accepted server-owned field: %v", value)
		}
	}
	for _, input := range []string{`{"categoryTitle":"x","categoryKey":1}`, `{"categoryTitle":"x","noteCount":2}`} {
		v, e := decode[contracts.SaveCategoryRequest](httptest.NewRequest("POST", "/", strings.NewReader(input)))
		check(v, e)
	}
	for _, field := range []string{"talkKey", "createTime", "updateTime"} {
		v, e := decode[contracts.SaveTalkRequest](httptest.NewRequest("POST", "/", strings.NewReader(`{"talkTitle":"x","content":"y","`+field+`":"forged"}`)))
		check(v, e)
	}
	v, e := decode[contracts.CreateFriendRequest](httptest.NewRequest("POST", "/", strings.NewReader(`{"friendKey":1}`)))
	check(v, e)
	tag, e := decode[contracts.CreateTagRequest](httptest.NewRequest("POST", "/", strings.NewReader(`{"title":"x","level":2}`)))
	check(tag, e)
	if _, e = tagCommand(contracts.CreateTagRequest{Title: "x", TagKey: 42}, 1); e == nil {
		t.Fatal("first-level key accepted")
	}
	if v, e := tagCommand(contracts.CreateTagRequest{Title: "x", TagKey: 42, FatherTag: "parent"}, 2); e != nil || v.TagKey != 42 {
		t.Fatal(v, e)
	}
}

func TestResourceMappingPreservesWireShapeAndHidesPassword(t *testing.T) {
	empty, _ := json.Marshal(mapList([]taxonomy.Category(nil), categoryView))
	if string(empty) != "[]" {
		t.Fatal(string(empty))
	}
	v := settings.Settings{UserPassword: "must-never-appear", UserAccount: "admin", Social: settings.Social{SocialGithub: "https://example.test"}}
	data, _ := json.Marshal(settingsView(v))
	if bytes.Contains(data, []byte("userPassword")) || bytes.Contains(data, []byte("must-never-appear")) || !bytes.Contains(data, []byte(`"socialGithub"`)) {
		t.Fatal("settings exposure/shape", string(data))
	}
	if roundtrip := settingsCommand(contracts.UpdateSettingsRequest{SiteSettings: settingsView(v).SiteSettings, UserPassword: "new-password"}); roundtrip.UserPassword != "new-password" || roundtrip.SocialGithub != v.SocialGithub {
		t.Fatal("settings command lost fields")
	}
	timestamp := domain.Timestamp{Time: time.Date(2026, 10, 18, 12, 34, 56, 0, domain.Location)}
	talk := talkView(talks.Talk{TalkKey: 7, CreateTime: timestamp})
	if talk.CreateTime == nil || *talk.CreateTime != "2026-10-18 12:34:56" || talk.UpdateTime != nil {
		t.Fatal(talk)
	}
	category := categoryView(taxonomy.Category{CategoryKey: 4, NoteCount: 5})
	if category.CategoryKey != 4 || category.NoteCount != 5 {
		t.Fatal(category)
	}
	friend := friendView(friends.Friend{FriendKey: 2, SiteURL: "https://example.test", Status: 1})
	if friend.FriendKey != 2 || friend.SiteURL != "https://example.test" || friend.Status != 1 {
		t.Fatal(friend)
	}
}

func TestEveryAdminContractRouteRequiresAuthentication(t *testing.T) {
	tokens := identity.NewTokens([]byte("contract-route-unit-random-32-bytes-key"), time.Hour)
	handler := New(Dependencies{Config: config.Config{MaxUploadBytes: 1024}, Tokens: tokens, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	for _, op := range contracts.Operations() {
		if op.Access != contracts.AdminAccess {
			continue
		}
		path := strings.NewReplacer("{id}", "1", "{level}", "1", "{filename}", "test.png").Replace(op.Path)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(op.Method, path, strings.NewReader("{}")))
		if w.Code != 401 {
			t.Errorf("%s %s: %d", op.Method, path, w.Code)
		}
	}
}
