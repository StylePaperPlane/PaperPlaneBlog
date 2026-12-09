package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"paperplane/core2/internal/contracts"
	"paperplane/core2/internal/domain"
	"paperplane/core2/internal/notes"
	"strings"
	"testing"
)

func TestWriteContractsRejectServerOwnedAndUnknownFields(t *testing.T) {
	for _, field := range []string{"noteKey", "createTime", "updateTime", "noteCategoryName"} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(`{"`+field+`":"forged"}`))
		if _, e := decode[contracts.CreateNoteRequest](r); e == nil {
			t.Fatal("server-owned create field accepted", field)
		}
		r = httptest.NewRequest("PATCH", "/", strings.NewReader(`{"`+field+`":"forged"}`))
		if _, e := decode[contracts.PatchNoteRequest](r); e == nil {
			t.Fatal("server-owned patch field accepted", field)
		}
	}
}
func TestWireResponsesAndTimeMappingAreExplicit(t *testing.T) {
	value := notes.Note{Summary: notes.Summary{NoteKey: 1, Status: "public"}, NoteContent: "private-body-export"}
	list, _ := json.Marshal(noteSummaries([]notes.Summary{value.Summary}))
	detail, _ := json.Marshal(noteDetail(value))
	if bytes.Contains(list, []byte("private-body-export")) || bytes.Contains(list, []byte("noteContent")) {
		t.Fatal("body in summary response")
	}
	if !bytes.Contains(detail, []byte("private-body-export")) {
		t.Fatal("body missing from detail")
	}
	canonical := "2026-10-18 14:15:16"
	parsed, e := parseNoteTime(&canonical)
	if e != nil || parsed.Format(domain.TimeLayout) != canonical {
		t.Fatal(e)
	}
	for _, raw := range []string{"2026-10-18T14:15:16Z", "2026-02-30 12:00:00", "", "2026-10-18 4:15:16"} {
		if _, e := parseNoteTime(&raw); e == nil {
			t.Fatal("noncanonical timestamp accepted", raw)
		}
	}
	if v, e := parseNoteTime(nil); v != nil || e != nil {
		t.Fatal("optional timestamp changed")
	}
}
