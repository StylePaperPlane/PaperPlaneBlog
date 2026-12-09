package contracts

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestCommittedContractMatchesGoTypes(t *testing.T) {
	generated, e := OpenAPI()
	if e != nil {
		t.Fatal(e)
	}
	saved, e := os.ReadFile("../../contracts/openapi.json")
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(bytes.ReplaceAll(saved, []byte("\r\n"), []byte("\n")), generated) {
		t.Fatal("regenerate contracts/openapi.json with go run ./cmd/export-contract contracts/openapi.json")
	}
}
func TestSummaryAndCommandsCannotSerializeServerOwnedFields(t *testing.T) {
	summary, _ := json.Marshal(NoteSummary{})
	detail, _ := json.Marshal(NoteDetail{})
	if bytes.Contains(summary, []byte("noteContent")) || !bytes.Contains(detail, []byte("noteContent")) {
		t.Fatal("list/detail types overlap")
	}
	for _, value := range []any{CreateNoteRequest{}, PatchNoteRequest{}} {
		kind := reflect.TypeOf(value)
		for _, field := range []string{"NoteKey", "CreateTime", "UpdateTime", "NoteCategoryName"} {
			if _, ok := kind.FieldByName(field); ok {
				t.Fatal("server-owned field in write contract", field)
			}
		}
	}
	seen := map[string]bool{}
	for _, op := range Operations() {
		if seen[op.Method+op.Path] {
			t.Fatal("duplicate contract route")
		}
		seen[op.Method+op.Path] = true
	}
}

func TestAllResourceOperationsDescribeTransportAndPermissions(t *testing.T) {
	data, e := OpenAPI()
	if e != nil {
		t.Fatal(e)
	}
	var doc map[string]any
	if e = json.Unmarshal(data, &doc); e != nil {
		t.Fatal(e)
	}
	paths := doc["paths"].(map[string]any)
	for _, op := range Operations() {
		wire := paths[op.Path].(map[string]any)[strings.ToLower(op.Method)].(map[string]any)
		_, secured := wire["security"]
		if secured != (op.Access == AdminAccess) {
			t.Fatal("security drift", op.ID)
		}
		if op.ID == "uploadImage" {
			if wire["requestBody"].(map[string]any)["content"].(map[string]any)["multipart/form-data"] == nil {
				t.Fatal("upload documented as JSON")
			}
		}
		if op.BinaryResponse {
			if wire["responses"].(map[string]any)["200"].(map[string]any)["content"].(map[string]any)["*/*"] == nil {
				t.Fatal("download documented as JSON")
			}
		}
	}
	ops := Operations()
	if ValidateOperations(append(ops, ops[0])) == nil {
		t.Fatal("duplicate operation accepted")
	}
	for _, kind := range []reflect.Type{reflect.TypeFor[SaveCategoryRequest](), reflect.TypeFor[SaveTalkRequest](), reflect.TypeFor[CreateFriendRequest]()} {
		for _, field := range []string{"CategoryKey", "NoteCount", "TalkKey", "CreateTime", "UpdateTime", "FriendKey"} {
			if _, ok := kind.FieldByName(field); ok {
				t.Fatal("server-owned field in command", kind, field)
			}
		}
	}
}
