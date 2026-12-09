package postgres

import (
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"paperplane/core2/internal/domain"
	"paperplane/core2/internal/talks"
)

func (s *Store) ListTalks(c context.Context, page, size int) (domain.Page[talks.Talk], error) {
	if _, _, e := domain.PageBounds(page, size, 100); e != nil {
		return domain.Page[talks.Talk]{}, e
	}
	tx, e := s.pool.BeginTx(c, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return domain.Page[talks.Talk]{}, e
	}
	defer tx.Rollback(context.WithoutCancel(c))
	var total int64
	if e = tx.QueryRow(c, "SELECT count(*) FROM public.talks").Scan(&total); e != nil {
		return domain.Page[talks.Talk]{}, e
	}
	rows, e := tx.Query(c, "SELECT talk_key,talk_title,content,create_time,update_time FROM public.talks ORDER BY create_time DESC,talk_key DESC LIMIT $1 OFFSET $2", size, (page-1)*size)
	if e != nil {
		return domain.Page[talks.Talk]{}, e
	}
	defer rows.Close()
	out := []talks.Talk{}
	for rows.Next() {
		var v talks.Talk
		var a, b pgtype.Timestamp
		if e = rows.Scan(&v.TalkKey, &v.TalkTitle, &v.Content, &a, &b); e != nil {
			return domain.Page[talks.Talk]{}, e
		}
		if a.Valid {
			v.CreateTime = domain.Timestamp{Time: a.Time}
		}
		if b.Valid {
			v.UpdateTime = domain.Timestamp{Time: b.Time}
		}
		out = append(out, v)
	}
	if e := rows.Err(); e != nil {
		return domain.Page[talks.Talk]{}, e
	}
	rows.Close()
	if e := tx.Commit(c); e != nil {
		return domain.Page[talks.Talk]{}, e
	}
	return domain.Page[talks.Talk]{Items: out, Total: total, Page: page, PageSize: size}, nil
}
func (s *Store) SaveTalk(c context.Context, id int64, v talks.Talk) error {
	if id == 0 {
		_, e := s.pool.Exec(c, "INSERT INTO public.talks(talk_title,content,create_time,update_time) VALUES($1,$2,$3::timestamp,$4::timestamp)", v.TalkTitle, v.Content, v.CreateTime.Database(), v.UpdateTime.Database())
		return translate(e)
	}
	tag, e := s.pool.Exec(c, "UPDATE public.talks SET talk_title=$1,content=$2,update_time=$3::timestamp WHERE talk_key=$4", v.TalkTitle, v.Content, v.UpdateTime.Database(), id)
	return affected(tag, e)
}
func (s *Store) DeleteTalk(c context.Context, id int64) error {
	tag, e := s.pool.Exec(c, "DELETE FROM public.talks WHERE talk_key=$1", id)
	return affected(tag, e)
}
