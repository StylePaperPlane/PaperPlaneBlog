package domain

import (
	"encoding/json"
	"testing"
)

func TestWallClockTimestampDoesNotDependOnHostZone(t *testing.T) {
	for _, input := range []string{`"2026-10-18 14:15:16"`, `"2026-10-18T06:15:16Z"`} {
		var v Timestamp
		if e := json.Unmarshal([]byte(input), &v); e != nil {
			t.Fatal(e)
		}
		out, _ := json.Marshal(v)
		if string(out) != `"2026-10-18 14:15:16"` {
			t.Fatalf("time changed: %s", out)
		}
	}
}
