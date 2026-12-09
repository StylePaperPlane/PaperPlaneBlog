package postgres

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"paperplane/core2/internal/domain"
	"paperplane/core2/internal/notes"
	"strings"
)

const summaryColumns = "n.note_key,n.note_title,n.description,n.cover,n.note_category,coalesce(n.note_tags,''),coalesce(n.is_top,0),n.status,n.create_time,n.publish_time,n.update_time,coalesce(c.category_title,'')"
const detailColumns = summaryColumns + ",n.note_content"

type scanner interface{ Scan(...any) error }

func scanSummary(row scanner, body *string) (notes.Summary, error) {
	var v notes.Summary
	var created, published, updated pgtype.Timestamp
	args := []any{&v.NoteKey, &v.NoteTitle, &v.Description, &v.Cover, &v.NoteCategory, &v.NoteTags, &v.IsTop, &v.Status, &created, &published, &updated, &v.NoteCategoryName}
	if body != nil {
		args = append(args, body)
	}
	e := row.Scan(args...)
	if created.Valid {
		v.CreateTime = domain.Timestamp{Time: created.Time}
	}
	if published.Valid {
		v.PublishTime = domain.Timestamp{Time: published.Time}
	}
	if updated.Valid {
		v.UpdateTime = domain.Timestamp{Time: updated.Time}
	}
	return v, translate(e)
}
func (s *Store) ListNotes(c context.Context, q notes.Query) (domain.Page[notes.Summary], error) {
	if q.PageSize < 1 || q.PageSize > 100 || q.Page < 1 || q.Page > 100000 {
		return domain.Page[notes.Summary]{}, domain.Fail(domain.Invalid, "Invalid query bounds")
	}
	columns := summaryColumns
	if q.Public {
		columns = strings.Replace(columns, "n.description", "left(n.description,600)", 1)
	}
	query := " FROM public.notes n LEFT JOIN public.categories c ON c.category_key=n.note_category WHERE TRUE"
	args := []any{}
	add := func(clause string, v any) { args = append(args, v); query += " AND " + fmt.Sprintf(clause, len(args)) }
	if q.Public {
		query += " AND n.status='public'"
	}
	if q.Title != "" {
		add("n.note_title ILIKE $%d", "%"+q.Title+"%")
	}
	if q.Categories != nil {
		add("c.category_title=$%d", *q.Categories)
	}
	if q.Top != nil && *q.Top != -1 {
		add("n.is_top=$%d", *q.Top)
	}
	if q.Status != nil {
		add("n.status=$%d", *q.Status)
	}
	if q.StartTime != nil {
		add("n.publish_time >= $%d::text::timestamp", q.StartTime.Database())
	}
	if q.EndTime != nil {
		add("n.publish_time <= $%d::text::timestamp", q.EndTime.Database())
	}
	for _, tag := range q.Tags {
		add("$%d::text=ANY(string_to_array(coalesce(n.note_tags,''),','))", fmt.Sprint(tag))
	}
	tx, e := s.pool.BeginTx(c, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return domain.Page[notes.Summary]{}, e
	}
	defer tx.Rollback(context.WithoutCancel(c))
	var total int64
	if e = tx.QueryRow(c, "SELECT count(*)"+query, args...).Scan(&total); e != nil {
		return domain.Page[notes.Summary]{}, e
	}
	query = "SELECT " + columns + query + " ORDER BY n.publish_time DESC,n.create_time DESC,n.note_key DESC"

	args = append(args, q.PageSize, (q.Page-1)*q.PageSize)
	query += fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)-1, len(args))
	rows, e := tx.Query(c, query, args...)
	if e != nil {
		return domain.Page[notes.Summary]{}, translate(e)
	}
	defer rows.Close()
	out := []notes.Summary{}
	for rows.Next() {
		v, e := scanSummary(rows, nil)
		if e != nil {
			return domain.Page[notes.Summary]{}, e
		}
		out = append(out, v)
	}
	if e := rows.Err(); e != nil {
		return domain.Page[notes.Summary]{}, e
	}
	rows.Close()
	if e := tx.Commit(c); e != nil {
		return domain.Page[notes.Summary]{}, e
	}
	return domain.Page[notes.Summary]{Items: out, Total: total, Page: q.Page, PageSize: q.PageSize}, nil
}
func (s *Store) FindNote(c context.Context, id int64, public bool) (notes.Note, error) {
	q := "SELECT " + detailColumns + " FROM public.notes n LEFT JOIN public.categories c ON c.category_key=n.note_category WHERE n.note_key=$1"
	if public {
		q += " AND n.status='public'"
	}
	var body string
	metadata, e := scanSummary(s.pool.QueryRow(c, q, id), &body)
	return notes.Note{Summary: metadata, NoteContent: body}, e
}
func lockCategory(c context.Context, tx pgx.Tx, id int64) error {
	var key int64
	return translate(tx.QueryRow(c, "SELECT category_key FROM public.categories WHERE category_key=$1 FOR KEY SHARE", id).Scan(&key))
}
func (s *Store) InsertNote(c context.Context, v notes.Note) error {
	return s.transaction(c, func(tx pgx.Tx) error {
		if e := lockCategory(c, tx, v.NoteCategory); e != nil {
			return e
		}
		_, e := tx.Exec(c, `INSERT INTO public.notes(note_title,note_content,description,cover,note_category,note_tags,is_top,status,create_time,publish_time,update_time) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9::text::timestamp,$10::text::timestamp,$11::text::timestamp)`, v.NoteTitle, v.NoteContent, v.Description, v.Cover, v.NoteCategory, v.NoteTags, v.IsTop, v.Status, v.CreateTime.Database(), v.PublishTime.Database(), v.UpdateTime.Database())
		return e
	})
}
func (s *Store) PatchNote(c context.Context, id int64, p notes.Patch) error {
	sets := []string{}
	args := []any{}
	add := func(k string, v any) {
		args = append(args, v)
		sets = append(sets, fmt.Sprintf("%s=$%d", k, len(args)))
	}
	if p.NoteTitle != nil {
		add("note_title", *p.NoteTitle)
	}
	if p.NoteContent != nil {
		add("note_content", *p.NoteContent)
	}
	if p.Description != nil {
		add("description", *p.Description)
	}
	if p.Cover != nil {
		add("cover", *p.Cover)
	}
	if p.NoteCategory != nil {
		add("note_category", *p.NoteCategory)
	}
	if p.NoteTags != nil {
		add("note_tags", *p.NoteTags)
	}
	if p.IsTop != nil {
		add("is_top", *p.IsTop)
	}
	if p.Status != nil {
		add("status", *p.Status)
	}
	if p.PublishTime != nil {
		add("publish_time", p.PublishTime.Database())
		sets[len(sets)-1] += "::text::timestamp"
	}
	if p.UpdateTime != nil {
		add("update_time", p.UpdateTime.Database())
		sets[len(sets)-1] += "::text::timestamp"
	}
	if len(sets) == 0 {
		return domain.Fail(domain.Invalid, "No fields to update")
	}
	args = append(args, id)
	return s.transaction(c, func(tx pgx.Tx) error {
		if p.NoteCategory != nil {
			if e := lockCategory(c, tx, *p.NoteCategory); e != nil {
				return e
			}
		}
		tag, e := tx.Exec(c, "UPDATE public.notes SET "+strings.Join(sets, ",")+fmt.Sprintf(" WHERE note_key=$%d", len(args)), args...)
		return affected(tag, e)
	})
}
func (s *Store) DeleteNotes(c context.Context, ids []int64) error {
	_, e := s.pool.Exec(c, "DELETE FROM public.notes WHERE note_key=ANY($1::bigint[])", ids)
	return translate(e)
}
