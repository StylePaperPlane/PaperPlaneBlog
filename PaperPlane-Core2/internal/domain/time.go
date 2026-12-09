package domain

import (
	"encoding/json"
	"fmt"
	"time"
	_ "time/tzdata"
)

var Location = func() *time.Location {
	l, e := time.LoadLocation("Asia/Shanghai")
	if e != nil {
		panic(e)
	}
	return l
}()

const TimeLayout = "2006-01-02 15:04:05"

// Timestamp is a wall clock in the existing PostgreSQL timestamp columns.
// It never shifts historical values by the machine's local timezone.
type Timestamp struct{ time.Time }

func Now() Timestamp { return Timestamp{time.Now().In(Location)} }
func (t Timestamp) MarshalJSON() ([]byte, error) {
	if t.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(t.Format(TimeLayout))
}
func (t *Timestamp) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		t.Time = time.Time{}
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	for _, layout := range []string{TimeLayout, time.RFC3339Nano, "2006-01-02T15:04:05"} {
		v, e := time.ParseInLocation(layout, s, Location)
		if e == nil {
			t.Time = v.In(Location)
			return nil
		}
	}
	return fmt.Errorf("invalid timestamp")
}
func (t Timestamp) Database() any {
	if t.IsZero() {
		return nil
	}
	return t.Format(TimeLayout)
}
