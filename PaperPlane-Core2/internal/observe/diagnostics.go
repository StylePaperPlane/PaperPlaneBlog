// Package observe records bounded, non-sensitive operational facts.
package observe

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"strconv"
	"syscall"
)

// ErrorFields deliberately does not call Error(): driver errors and panic values
// can contain credentials, SQL parameters, paths or verification tokens.
func ErrorFields(err error) []any {
	fields := []any{"errorType", fmt.Sprintf("%T", err)}
	category := "internal"
	var sql interface{ SQLState() string }
	var ioErr *os.PathError
	var network net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		category = "deadline"
	case errors.Is(err, context.Canceled):
		category = "cancelled"
	case errors.As(err, &sql):
		category = "database"
		state := sql.SQLState()
		valid := len(state) == 5
		for _, r := range state {
			if !(r >= '0' && r <= '9' || r >= 'A' && r <= 'Z') {
				valid = false
			}
		}
		if valid {
			fields = append(fields, "sqlstate", state)
		}
	case errors.As(err, &ioErr):
		category = "filesystem"
		var errno syscall.Errno
		if errors.As(ioErr, &errno) {
			fields = append(fields, "errno", uint64(errno))
		}
	case errors.As(err, &network):
		category = "network"
	}
	return append(fields, "category", category)
}
func Stack() []string {
	pcs := make([]uintptr, 32)
	n := runtime.Callers(2, pcs)
	frames := runtime.CallersFrames(pcs[:n])
	out := []string{}
	for {
		f, more := frames.Next()
		out = append(out, f.Function+" "+f.File+":"+strconv.Itoa(f.Line))
		if !more {
			break
		}
	}
	return out
}
