package observe

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
)

type secretError struct{ state string }

func (e *secretError) Error() string    { return "password=secret token=private raw-sql-value" }
func (e *secretError) SQLState() string { return e.state }
func TestDiagnosticsExposeCategoryWithoutSensitiveErrorText(t *testing.T) {
	fields := fmt.Sprint(ErrorFields(errors.Join(errors.New("Authorization: secret"), &secretError{state: "23505"})))
	if !strings.Contains(fields, "database") || !strings.Contains(fields, "23505") {
		t.Fatal("database diagnostic lost", fields)
	}
	for _, secret := range []string{"password=", "Authorization:", "private", "raw-sql"} {
		if strings.Contains(fields, secret) {
			t.Fatal("sensitive error text leaked", fields)
		}
	}
	unsafe := fmt.Sprint(ErrorFields(&secretError{state: "secret-state"}))
	if strings.Contains(unsafe, "secret-state") {
		t.Fatal("unbounded driver state logged")
	}
	ioFields := fmt.Sprint(ErrorFields(&os.PathError{Op: "open", Path: "/private/secret.env", Err: syscall.EACCES}))
	if !strings.Contains(ioFields, "filesystem") || strings.Contains(ioFields, "secret.env") {
		t.Fatal("unsafe filesystem diagnostics", ioFields)
	}
	stack := strings.Join(Stack(), "\n")
	if !strings.Contains(stack, "TestDiagnosticsExposeCategory") || strings.Contains(stack, "password=") {
		t.Fatal("unsafe/missing stack", stack)
	}
}
