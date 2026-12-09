package integration

import (
	"encoding/json"
	"math"
	"net/url"
	"paperplane/core2/internal/contracts"
	"reflect"
	"strings"
	"testing"
)

// Validate real HTTP successes against the same Go DTOs used for OpenAPI. This
// catches accidental domain serialization, absent fields and null list drift.
func assertResponseContract(t *testing.T, method, rawPath string, body []byte) {
	t.Helper()
	u, e := url.Parse(rawPath)
	if e != nil {
		t.Fatal(e)
	}
	for _, op := range contracts.Operations() {
		if op.Method != method || !routeMatches(op.Path, u.Path) || op.BinaryResponse {
			continue
		}
		var value any
		if e := json.Unmarshal(body, &value); e != nil {
			t.Fatal(e)
		}
		assertWireValue(t, op.Response, value, op.ID)
		return
	}
	if strings.HasPrefix(u.Path, "/api/v2/") {
		t.Fatalf("successful route absent from contract: %s %s", method, u.Path)
	}
}
func routeMatches(template, path string) bool {
	a, b := strings.Split(template, "/"), strings.Split(path, "/")
	if len(a) != len(b) {
		return false
	}
	for i, part := range a {
		if !(strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}")) && part != b[i] {
			return false
		}
	}
	return true
}
func assertWireValue(t *testing.T, kind reflect.Type, value any, path string) {
	t.Helper()
	if kind.Kind() == reflect.Pointer {
		if value != nil {
			assertWireValue(t, kind.Elem(), value, path)
		}
		return
	}
	switch kind.Kind() {
	case reflect.Interface:
		if value != nil {
			t.Fatalf("%s: empty data must be null", path)
		}
	case reflect.String:
		if _, ok := value.(string); !ok {
			t.Fatalf("%s: expected string, got %T", path, value)
		}
	case reflect.Bool:
		if _, ok := value.(bool); !ok {
			t.Fatalf("%s: expected bool, got %T", path, value)
		}
	case reflect.Int, reflect.Int64:
		n, ok := value.(float64)
		if !ok || math.Trunc(n) != n {
			t.Fatalf("%s: expected integer, got %v", path, value)
		}
	case reflect.Slice:
		list, ok := value.([]any)
		if !ok {
			t.Fatalf("%s: expected array, got %T", path, value)
		}
		for _, item := range list {
			assertWireValue(t, kind.Elem(), item, path+"[]")
		}
	case reflect.Struct:
		object, ok := value.(map[string]any)
		if !ok {
			t.Fatalf("%s: expected object, got %T", path, value)
		}
		fields := map[string]reflect.StructField{}
		var collect func(reflect.Type)
		collect = func(k reflect.Type) {
			for i := 0; i < k.NumField(); i++ {
				f := k.Field(i)
				if f.Anonymous {
					collect(f.Type)
				} else {
					fields[strings.Split(f.Tag.Get("json"), ",")[0]] = f
				}
			}
		}
		collect(kind)
		for name := range object {
			if _, ok := fields[name]; !ok {
				t.Fatalf("%s: unexpected field %s", path, name)
			}
		}
		for name, field := range fields {
			v, exists := object[name]
			if !exists {
				if !strings.Contains(field.Tag.Get("json"), ",omitempty") {
					t.Fatalf("%s: missing %s", path, name)
				}
				continue
			}
			assertWireValue(t, field.Type, v, path+"."+name)
		}
	default:
		t.Fatalf("unsupported contract type: %s", kind)
	}
}
