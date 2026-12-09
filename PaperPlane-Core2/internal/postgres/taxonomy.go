package postgres

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"paperplane/core2/internal/domain"
	"paperplane/core2/internal/taxonomy"
)

func (s *Store) ListCategories(c context.Context) ([]taxonomy.Category, error) {
	rows, e := s.pool.Query(c, `SELECT c.category_key,c.category_title,c.path_name,c.introduce,c.icon,rtrim(c.color),count(n.note_key) FROM public.categories c LEFT JOIN public.notes n ON n.note_category=c.category_key AND n.status='public' GROUP BY c.category_key ORDER BY c.category_key`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []taxonomy.Category{}
	for rows.Next() {
		var v taxonomy.Category
		if e = rows.Scan(&v.CategoryKey, &v.CategoryTitle, &v.PathName, &v.Introduce, &v.Icon, &v.Color, &v.NoteCount); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *Store) SaveCategory(c context.Context, id int64, v taxonomy.Category) error {
	if id == 0 {
		_, e := s.pool.Exec(c, `INSERT INTO public.categories(category_title,path_name,introduce,icon,color) VALUES($1,$2,$3,$4,$5)`, v.CategoryTitle, v.PathName, v.Introduce, v.Icon, v.Color)
		return translate(e)
	}
	tag, e := s.pool.Exec(c, `UPDATE public.categories SET category_title=$1,path_name=$2,introduce=$3,icon=$4,color=$5 WHERE category_key=$6`, v.CategoryTitle, v.PathName, v.Introduce, v.Icon, v.Color, id)
	return affected(tag, e)
}
func (s *Store) DeleteCategories(c context.Context, ids []int64) error {
	return s.transaction(c, func(tx pgx.Tx) error {
		rows, e := tx.Query(c, "SELECT category_key FROM public.categories WHERE category_key=ANY($1::bigint[]) ORDER BY category_key FOR UPDATE", ids)
		if e != nil {
			return e
		}
		rows.Close()
		var used bool
		if e = tx.QueryRow(c, "SELECT EXISTS(SELECT 1 FROM public.notes WHERE note_category=ANY($1::bigint[]))", ids).Scan(&used); e != nil {
			return e
		}
		if used {
			return domain.Fail(domain.Conflict, "Move articles before deleting their category")
		}
		_, e = tx.Exec(c, "DELETE FROM public.categories WHERE category_key=ANY($1::bigint[])", ids)
		return e
	})
}
func tagTable(level int) string {
	if level == 1 {
		return "public.tag_level_1"
	}
	return "public.tag_level_2"
}
func (s *Store) ListTags(c context.Context, level int) ([]taxonomy.Tag, error) {
	q := "SELECT tag_key,title,level,rtrim(color)"
	if level == 2 {
		q += ",father_tag"
	}
	q += " FROM " + tagTable(level) + " ORDER BY tag_key"
	rows, e := s.pool.Query(c, q)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []taxonomy.Tag{}
	for rows.Next() {
		var v taxonomy.Tag
		args := []any{&v.TagKey, &v.Title, &v.Level, &v.Color}
		if level == 2 {
			args = append(args, &v.FatherTag)
		}
		if e = rows.Scan(args...); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *Store) InsertTag(c context.Context, level int, v taxonomy.Tag) error {
	if level == 1 {
		_, e := s.pool.Exec(c, "INSERT INTO public.tag_level_1(title,color,level) VALUES($1,$2,1)", v.Title, v.Color)
		return translate(e)
	}
	return s.transaction(c, func(tx pgx.Tx) error {
		var parent int64
		if e := tx.QueryRow(c, "SELECT tag_key FROM public.tag_level_1 WHERE title=$1 FOR KEY SHARE", v.FatherTag).Scan(&parent); e != nil {
			return e
		}
		_, e := tx.Exec(c, "INSERT INTO public.tag_level_2(tag_key,title,color,father_tag,level) VALUES($1,$2,$3,$4,2)", v.TagKey, v.Title, v.Color, v.FatherTag)
		return e
	})
}
func (s *Store) DeleteTags(c context.Context, v taxonomy.DeleteTags) error {
	return s.transaction(c, func(tx pgx.Tx) error {
		var children bool
		if e := tx.QueryRow(c, `SELECT EXISTS(SELECT 1 FROM public.tag_level_2 WHERE father_tag IN(SELECT title FROM public.tag_level_1 WHERE tag_key=ANY($1::bigint[])) AND NOT(tag_key=ANY(COALESCE($2::bigint[], ARRAY[]::bigint[]))))`, v.LevelOne, v.LevelTwo).Scan(&children); e != nil {
			return e
		}
		if children {
			return domain.Fail(domain.Conflict, "Delete child tags first or include them")
		}
		for level, ids := range map[int][]int64{1: v.LevelOne, 2: v.LevelTwo} {
			if len(ids) > 0 {
				_, e := tx.Exec(c, fmt.Sprintf("DELETE FROM %s WHERE tag_key=ANY($1::bigint[])", tagTable(level)), ids)
				if e != nil {
					return e
				}
			}
		}
		return nil
	})
}
