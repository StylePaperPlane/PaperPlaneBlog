package httpapi

import (
	"encoding/json"
	"net/http"
	"paperplane/core2/internal/contracts"
	"paperplane/core2/internal/domain"
	"strconv"
)

func pageQuery(r *http.Request, defaultSize int) (int, int, error) {
	page, size := 1, defaultSize
	for key, target := range map[string]*int{"page": &page, "pageSize": &size} {
		if raw, exists := r.URL.Query()[key]; exists {
			if len(raw) != 1 {
				return 0, 0, domain.Fail(domain.Invalid, "Invalid pagination")
			}
			v, e := strconv.Atoi(raw[0])
			if e != nil || v < 1 {
				return 0, 0, domain.Fail(domain.Invalid, "Invalid pagination")
			}
			*target = v
		}
	}
	return domain.PageBounds(page, size, defaultSize)
}
func respondPage[A, B any](w http.ResponseWriter, page domain.Page[A], convert func(A) B) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(contracts.PagedEnvelope[B]{Code: 200, Message: "ok", Data: mapList(page.Items, convert), Total: page.Total, Page: page.Page, PageSize: page.PageSize})
}
