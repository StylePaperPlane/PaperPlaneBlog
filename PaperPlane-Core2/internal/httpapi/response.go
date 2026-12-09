package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"paperplane/core2/internal/contracts"
	"paperplane/core2/internal/domain"
	"paperplane/core2/internal/observe"
	"strconv"
)

func respond(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(contracts.Envelope[any]{Code: 200, Message: "ok", Data: data})
}
func (s *Server) fail(w http.ResponseWriter, e error) {
	status := 500
	message := "Internal service error"
	var problem *domain.Error
	if errors.As(e, &problem) {
		message = problem.Message
		switch problem.Kind {
		case domain.Invalid:
			status = 400
		case domain.Missing:
			status = 404
		case domain.Conflict:
			status = 409
		case domain.Unauthorized:
			status = 401
		case domain.Unavailable:
			status = 503
		}
	} else {
		s.Log.Error("request failed", append(requestFields(w), observe.ErrorFields(e)...)...)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if status == 503 {
		s.Log.Warn("request dependency unavailable", append(requestFields(w), observe.ErrorFields(e)...)...)
	}
	_ = json.NewEncoder(w).Encode(contracts.ErrorResponse{Code: status, Message: message, RequestID: w.Header().Get("X-Request-ID")})
}
func decode[T any](r *http.Request) (T, error) {
	var v T
	limit := &io.LimitedReader{R: r.Body, N: 2_100_001}
	d := json.NewDecoder(limit)
	d.DisallowUnknownFields()
	if d.Decode(&v) != nil {
		return v, domain.Fail(domain.Invalid, "Invalid JSON body")
	}
	if e := d.Decode(new(any)); e != io.EOF {
		return v, domain.Fail(domain.Invalid, "A single JSON value is required")
	}
	if limit.N <= 0 {
		return v, domain.Fail(domain.Invalid, "JSON body too large")
	}
	return v, nil
}
func pathID(r *http.Request) (int64, error) {
	n, e := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if e != nil {
		return 0, domain.Fail(domain.Invalid, "Invalid record ID")
	}
	return n, domain.ID(n)
}
func level(r *http.Request) (int, error) {
	n, e := strconv.Atoi(r.PathValue("level"))
	if e != nil || n != 1 && n != 2 {
		return 0, domain.Fail(domain.Invalid, "Invalid tag level")
	}
	return n, nil
}
