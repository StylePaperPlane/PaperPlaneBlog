package domain

import "fmt"

type Kind string

const (
	Invalid      Kind = "invalid"
	Missing      Kind = "missing"
	Conflict     Kind = "conflict"
	Unauthorized Kind = "unauthorized"
	Unavailable  Kind = "unavailable"
)

type Error struct {
	Kind    Kind
	Message string
	Cause   error
}

func (e *Error) Error() string          { return e.Message }
func (e *Error) Unwrap() error          { return e.Cause }
func Fail(k Kind, message string) error { return &Error{Kind: k, Message: message} }
func Wrap(k Kind, message string, cause error) error {
	return &Error{Kind: k, Message: message, Cause: cause}
}
func Require(ok bool, message string) error {
	if !ok {
		return Fail(Invalid, message)
	}
	return nil
}
func ID(id int64) error { return Require(id > 0, "ID must be positive") }
func IDs(ids []int64) error {
	if len(ids) == 0 || len(ids) > 500 {
		return Fail(Invalid, "Select 1..500 records")
	}
	for _, id := range ids {
		if err := ID(id); err != nil {
			return err
		}
	}
	return nil
}
func Text(value string, max int, field string) error {
	n := len([]rune(value))
	if n == 0 || n > max {
		return Fail(Invalid, fmt.Sprintf("%s must contain 1..%d characters", field, max))
	}
	return nil
}
