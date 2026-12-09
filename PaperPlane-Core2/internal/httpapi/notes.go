package httpapi

import (
	"context"
	"net/http"
	"paperplane/core2/internal/contracts"
	"paperplane/core2/internal/notes"
	"time"
)

func (s *Server) noteList(admin, top, paged bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := notes.Query{Paged: paged}
		if top {
			v := 1
			q.Top = &v
		}
		defaultSize := 100
		if paged {
			defaultSize = 4
			v := 0
			q.Top = &v
		}
		page, size, e := pageQuery(r, defaultSize)
		if e != nil {
			s.fail(w, e)
			return
		}
		q.Page = page
		q.PageSize = size

		v, e := s.Notes.List(r.Context(), q, admin)
		if e != nil {
			s.fail(w, e)
			return
		}
		respondPage(w, v, noteSummary)
	}
}
func (s *Server) noteFind(admin bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, e := pathID(r)
		if e != nil {
			s.fail(w, e)
			return
		}
		v, e := s.Notes.Find(r.Context(), id, admin)
		if e != nil {
			s.fail(w, e)
			return
		}
		if !admin && r.Method == http.MethodGet && s.Analytics != nil {
			countCtx, cancel := context.WithTimeout(r.Context(), 150*time.Millisecond)
			if err := s.Analytics.Visit(countCtx, id); err != nil {
				s.Metrics.DependencyFailure("analytics")
			}
			cancel()
		}
		respond(w, noteDetail(v))
	}
}
func (s *Server) noteSearch(admin bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		input, e := decode[contracts.SearchNotesRequest](r)
		if e != nil {
			s.fail(w, e)
			return
		}
		q, e := noteQuery(input)
		if e != nil {
			s.fail(w, e)
			return
		}
		v, e := s.Notes.List(r.Context(), q, admin)
		if e != nil {
			s.fail(w, e)
			return
		}
		respondPage(w, v, noteSummary)
	}
}
func (s *Server) noteCreate(w http.ResponseWriter, r *http.Request) {
	input, e := decode[contracts.CreateNoteRequest](r)
	var v notes.Create
	if e == nil {
		v, e = noteCreate(input)
	}
	if e == nil {
		e = s.Notes.Create(r.Context(), v)
	}
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, nil)
}
func (s *Server) noteUpdate(w http.ResponseWriter, r *http.Request) {
	id, e := pathID(r)
	if e != nil {
		s.fail(w, e)
		return
	}
	input, e := decode[contracts.PatchNoteRequest](r)
	var p notes.Patch
	if e == nil {
		p, e = notePatch(input)
	}
	if e == nil {
		e = s.Notes.Update(r.Context(), id, p)
	}
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, nil)
}
func (s *Server) noteDelete(w http.ResponseWriter, r *http.Request) {
	ids, e := decode[[]int64](r)
	if e == nil {
		e = s.Notes.Delete(r.Context(), ids)
	}
	if e != nil {
		s.fail(w, e)
		return
	}
	respond(w, nil)
}
