package filestore

import (
	"context"
	"errors"
	"io"
	"os"
	"paperplane/core2/internal/fileaudit"
	"strings"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
)

func (s *Local) Walk(ctx context.Context, visit func([]fileaudit.Object) error) error {
	dir, e := s.root.Open(".")
	if e != nil {
		return e
	}
	defer dir.Close()
	seen := 0
	for {
		entries, e := dir.ReadDir(fileaudit.PageSize)
		if e != nil && e != io.EOF {
			return e
		}
		objects := []fileaudit.Object{}
		for _, entry := range entries {
			seen++
			if seen > fileaudit.MaxObjects {
				return errors.New("file audit directory limit")
			}
			if e := ctx.Err(); e != nil {
				return e
			}
			if !validKey(entry.Name()) {
				continue
			}
			info, e := entry.Info()
			if e != nil {
				return e
			}
			if !info.Mode().IsRegular() {
				continue
			} // never follow symlinks or subdirectories
			objects = append(objects, fileaudit.Object{Key: entry.Name(), Modified: info.ModTime()})
		}
		if len(objects) > 0 {
			if e := visit(objects); e != nil {
				return e
			}
		}
		if e == io.EOF {
			return nil
		}
	}
}
func (s *OSS) Walk(ctx context.Context, visit func([]fileaudit.Object) error) error {
	token := ""
	seen := 0
	for {
		result, e := s.bucket.ListObjectsV2(oss.Prefix(s.prefix), oss.ContinuationToken(token), oss.MaxKeys(fileaudit.PageSize), oss.WithContext(ctx))
		if e != nil {
			return e
		}
		objects := []fileaudit.Object{}
		for _, v := range result.Objects {
			seen++
			if seen > fileaudit.MaxObjects {
				return errors.New("file audit OSS listing limit")
			}
			key := strings.TrimPrefix(v.Key, s.prefix)
			if validKey(key) {
				objects = append(objects, fileaudit.Object{Key: key, Modified: v.LastModified})
			}
		}
		if len(objects) > 0 {
			if e := visit(objects); e != nil {
				return e
			}
		}
		if !result.IsTruncated {
			return nil
		}
		if result.NextContinuationToken == "" || result.NextContinuationToken == token {
			return errors.New("invalid OSS inventory cursor")
		}
		token = result.NextContinuationToken
	}
}

func (s *Local) Exists(ctx context.Context, key string) (bool, error) {
	if e := ctx.Err(); e != nil {
		return false, e
	}
	if !validKey(key) {
		return false, errors.New("invalid inventory key")
	}
	info, e := s.root.Lstat(key)
	if os.IsNotExist(e) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	return info.Mode().IsRegular(), nil
}
func (s *OSS) Exists(ctx context.Context, key string) (bool, error) {
	if !validKey(key) {
		return false, errors.New("invalid inventory key")
	}
	return s.bucket.IsObjectExist(s.prefix+key, oss.WithContext(ctx))
}
