package httpapi

import (
	"net/http"
	"regexp"
	"strings"

	"paperplane/core2/internal/analytics"
	"paperplane/core2/internal/contracts"
	"paperplane/core2/internal/domain"
)

var analyticsLease = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func (s *Server) analyticsReady(w http.ResponseWriter) bool {
	if s.Analytics == nil {
		s.fail(w, domain.Fail(domain.Unavailable, "Analytics unavailable"))
		return false
	}
	return true
}

func (s *Server) analyticsVisit(w http.ResponseWriter, r *http.Request) {
	if !s.analyticsReady(w) {
		return
	}
	if err := s.Analytics.Visit(r.Context(), 0); err != nil {
		s.fail(w, err)
		return
	}
	respond(w, nil)
}

func (s *Server) analyticsPlay(w http.ResponseWriter, r *http.Request) {
	if !s.analyticsReady(w) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	input, err := decode[contracts.MusicPlayRequest](r)
	if err == nil && !analyticsLease.MatchString(input.LeaseID) {
		err = domain.Fail(domain.Invalid, "Invalid playback lease")
	}
	if err == nil {
		err = s.Analytics.Play(r.Context(), strings.ToLower(input.LeaseID))
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	respond(w, nil)
}

func overviewCounts(counter analytics.Counter) contracts.AnalyticsCounts {
	var week int64
	for _, count := range counter.Days {
		week += count
	}
	return contracts.AnalyticsCounts{Lifetime: counter.Lifetime, Week: week, Today: counter.Days[6]}
}

func (s *Server) analyticsReport(w http.ResponseWriter, r *http.Request) {
	if !s.analyticsReady(w) {
		return
	}
	report, err := s.Analytics.Report(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	entry := func(e analytics.Entry) contracts.AnalyticsEntry {
		return contracts.AnalyticsEntry{ID: e.ID, Title: e.Title, AnalyticsCounts: overviewCounts(e.Counter)}
	}
	view := contracts.AnalyticsReport{
		Timezone: domain.Location.String(), Site: overviewCounts(report.Site), Days: make([]contracts.AnalyticsDay, 7),
		Articles: mapList(report.Articles, entry), Music: mapList(report.Music, entry), MusicActive: report.Music != nil,
	}
	for i, date := range report.Dates {
		view.Days[i] = contracts.AnalyticsDay{Date: date, Count: report.Site.Days[i]}
	}
	respond(w, view)
}
