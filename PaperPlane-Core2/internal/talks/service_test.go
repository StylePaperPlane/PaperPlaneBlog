package talks

import (
	"context"
	"errors"
	"paperplane/core2/internal/domain"
	"testing"
	"time"
)

type talkRepository struct {
	Repository
	saved []Talk
	ids   []int64
	err   error
}

func (r *talkRepository) SaveTalk(_ context.Context, id int64, v Talk) error {
	r.saved = append(r.saved, v)
	r.ids = append(r.ids, id)
	return r.err
}
func TestTalkSaveUsesServerClockAndValidatesBeforePersistence(t *testing.T) {
	r := &talkRepository{}
	s := New(r)
	now := domain.Timestamp{Time: time.Date(2026, 10, 18, 12, 0, 0, 0, domain.Location)}
	s.now = func() domain.Timestamp { return now }
	for _, id := range []int64{0, 7} {
		if e := s.Save(context.Background(), id, Save{TalkTitle: " title ", Content: "body"}); e != nil {
			t.Fatal(e)
		}
	}
	for i, v := range r.saved {
		if v.TalkTitle != "title" || !v.CreateTime.Equal(now.Time) || !v.UpdateTime.Equal(now.Time) || v.TalkKey != 0 || r.ids[i] != []int64{0, 7}[i] {
			t.Fatal(v)
		}
	}
	for _, v := range []Save{{}, {TalkTitle: "title"}, {Content: "body"}} {
		if e := s.Save(context.Background(), 0, v); e == nil {
			t.Fatal("invalid talk accepted")
		}
	}
	if e := s.Save(context.Background(), -1, Save{TalkTitle: "title", Content: "body"}); e == nil {
		t.Fatal("invalid ID accepted")
	}
	if len(r.saved) != 2 {
		t.Fatal("invalid commands reached storage")
	}
	r.err = errors.New("storage failure")
	if e := s.Save(context.Background(), 0, Save{TalkTitle: "title", Content: "body"}); !errors.Is(e, r.err) {
		t.Fatal("storage failure hidden")
	}
}
