package postgres

import (
	"context"
	"paperplane/core2/internal/friends"
)

func (s *Store) ListFriends(c context.Context) ([]friends.Friend, error) {
	rows, e := s.pool.Query(c, "SELECT friend_key,status,site_name,avatar,site_url,coalesce(description,'') FROM public.friends ORDER BY friend_key")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []friends.Friend{}
	for rows.Next() {
		var v friends.Friend
		if e = rows.Scan(&v.FriendKey, &v.Status, &v.SiteName, &v.Avatar, &v.SiteURL, &v.Description); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *Store) InsertFriend(c context.Context, v friends.Friend) error {
	_, e := s.pool.Exec(c, "INSERT INTO public.friends(site_name,avatar,site_url,description,status) VALUES($1,$2,$3,$4,$5)", v.SiteName, v.Avatar, v.SiteURL, v.Description, v.Status)
	return translate(e)
}
func (s *Store) DeleteFriends(c context.Context, ids []int64) error {
	_, e := s.pool.Exec(c, "DELETE FROM public.friends WHERE friend_key=ANY($1::bigint[])", ids)
	return translate(e)
}
