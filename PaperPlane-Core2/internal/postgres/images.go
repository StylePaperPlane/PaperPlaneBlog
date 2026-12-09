package postgres

import (
	"context"
	"github.com/jackc/pgx/v5"
	"paperplane/core2/internal/images"
)

func (s *Store) ListImages(c context.Context, f string) ([]images.Image, error) {
	rows, e := s.pool.Query(c, "SELECT image_key,image_url,folder_name FROM public.images WHERE folder_name=$1 ORDER BY image_key DESC", f)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []images.Image{}
	for rows.Next() {
		var v images.Image
		if e = rows.Scan(&v.ImageKey, &v.ImageURL, &v.FolderName); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *Store) ListFolders(c context.Context) ([]images.Folder, error) {
	rows, e := s.pool.Query(c, "SELECT f.folder_key,f.folder_name,count(i.image_key) FROM public.image_folders f LEFT JOIN public.images i ON i.folder_name=f.folder_name GROUP BY f.folder_key,f.folder_name ORDER BY f.folder_key")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []images.Folder{}
	for rows.Next() {
		var v images.Folder
		if e = rows.Scan(&v.FolderKey, &v.FolderName, &v.ImageCount); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func createFolder(c context.Context, tx pgx.Tx, f string) error {
	_, e := tx.Exec(c, "INSERT INTO public.image_folders(folder_name) VALUES($1) ON CONFLICT(folder_name) DO NOTHING", f)
	return e
}
func (s *Store) CreateFolder(c context.Context, f string) error {
	_, e := s.pool.Exec(c, "INSERT INTO public.image_folders(folder_name) VALUES($1) ON CONFLICT(folder_name) DO NOTHING", f)
	return translate(e)
}
func (s *Store) RegisterImage(c context.Context, url, folder string) error {
	return s.transaction(c, func(tx pgx.Tx) error {
		if e := createFolder(c, tx, folder); e != nil {
			return e
		}
		_, e := tx.Exec(c, "INSERT INTO public.images(image_url,folder_name) VALUES($1,$2)", url, folder)
		return e
	})
}
func (s *Store) DeleteImages(c context.Context, urls []string) error {
	_, e := s.pool.Exec(c, "DELETE FROM public.images WHERE image_url=ANY($1::text[])", urls)
	return translate(e)
}
func (s *Store) MoveImages(c context.Context, urls []string, folder string) error {
	return s.transaction(c, func(tx pgx.Tx) error {
		if e := createFolder(c, tx, folder); e != nil {
			return e
		}
		_, e := tx.Exec(c, "UPDATE public.images SET folder_name=$1 WHERE image_url=ANY($2::text[])", folder, urls)
		return e
	})
}
