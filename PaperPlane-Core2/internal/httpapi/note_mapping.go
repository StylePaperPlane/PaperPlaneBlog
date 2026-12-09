package httpapi

import (
	"paperplane/core2/internal/contracts"
	"paperplane/core2/internal/domain"
	"paperplane/core2/internal/notes"
	"time"
)

func wireTime(t domain.Timestamp) *string {
	if t.IsZero() {
		return nil
	}
	value := t.Format(domain.TimeLayout)
	return &value
}
func parseNoteTime(raw *string) (*domain.Timestamp, error) {
	if raw == nil {
		return nil, nil
	}
	t, e := time.ParseInLocation(domain.TimeLayout, *raw, domain.Location)
	if e != nil || t.Format(domain.TimeLayout) != *raw {
		return nil, domain.Fail(domain.Invalid, "Timestamp must use YYYY-MM-DD HH:mm:ss")
	}
	return &domain.Timestamp{Time: t}, nil
}
func noteSummary(v notes.Summary) contracts.NoteSummary {
	return contracts.NoteSummary{NoteKey: v.NoteKey, NoteTitle: v.NoteTitle, Description: v.Description, Cover: v.Cover, NoteCategory: v.NoteCategory, NoteCategoryName: v.NoteCategoryName, NoteTags: v.NoteTags, IsTop: v.IsTop, Status: v.Status, CreateTime: wireTime(v.CreateTime), PublishTime: wireTime(v.PublishTime), UpdateTime: wireTime(v.UpdateTime)}
}
func noteSummaries(values []notes.Summary) []contracts.NoteSummary {
	out := make([]contracts.NoteSummary, 0, len(values))
	for _, v := range values {
		out = append(out, noteSummary(v))
	}
	return out
}
func noteDetail(v notes.Note) contracts.NoteDetail {
	return contracts.NoteDetail{NoteSummary: noteSummary(v.Summary), NoteContent: v.NoteContent}
}
func noteCreate(v contracts.CreateNoteRequest) (notes.Create, error) {
	published, e := parseNoteTime(v.PublishTime)
	if e != nil {
		return notes.Create{}, e
	}
	out := notes.Create{NoteTitle: v.NoteTitle, NoteContent: v.NoteContent, Description: v.Description, Cover: v.Cover, NoteCategory: v.NoteCategory, NoteTags: v.NoteTags, IsTop: v.IsTop, Status: v.Status}
	if published != nil {
		out.PublishTime = *published
	}
	return out, nil
}
func notePatch(v contracts.PatchNoteRequest) (notes.Patch, error) {
	published, e := parseNoteTime(v.PublishTime)
	return notes.Patch{NoteTitle: v.NoteTitle, NoteContent: v.NoteContent, Description: v.Description, Cover: v.Cover, NoteCategory: v.NoteCategory, NoteTags: v.NoteTags, IsTop: v.IsTop, Status: v.Status, PublishTime: published}, e
}
func noteQuery(v contracts.SearchNotesRequest) (notes.Query, error) {
	start, e := parseNoteTime(v.StartTime)
	if e != nil {
		return notes.Query{}, e
	}
	end, e := parseNoteTime(v.EndTime)
	if e != nil {
		return notes.Query{}, e
	}
	return notes.Query{Page: v.Page, PageSize: v.PageSize, Title: v.Title, Categories: v.Categories, Top: v.Top, Tags: v.Tags, StartTime: start, EndTime: end, Status: v.Status}, nil
}
