package filestore

import (
	"context"
	"github.com/aliyun/aliyun-oss-go-sdk/oss"
	"io"
	"net/url"
	"paperplane/core2/internal/domain"
	"paperplane/core2/internal/images"
	"strconv"
	"strings"
)

type OSS struct {
	bucket *oss.Bucket
	prefix string
	public string
}

func NewOSS(endpoint, bucket, access, secret, prefix string) (*OSS, error) {
	if endpoint == "" || bucket == "" || access == "" || secret == "" {
		return nil, domain.Fail(domain.Invalid, "Incomplete OSS configuration")
	}
	endpoint = strings.TrimPrefix(endpoint, "https://")
	if strings.ContainsAny(endpoint, "/:") {
		return nil, domain.Fail(domain.Invalid, "OSS endpoint must be a hostname")
	}
	client, e := oss.New("https://"+endpoint, access, secret, oss.Timeout(10, 60))
	if e != nil {
		return nil, e
	}
	b, e := client.Bucket(bucket)
	if e != nil {
		return nil, e
	}
	prefix = strings.Trim(prefix, "/")
	if prefix != "" {
		prefix += "/"
	}
	return &OSS{b, prefix, "https://" + bucket + "." + endpoint + "/" + prefix}, nil
}
func (s *OSS) URL(k string) string { return s.public + k }
func (s *OSS) Key(v string) (string, bool) {
	if !strings.HasPrefix(v, s.public) {
		return "", false
	}
	k := strings.TrimPrefix(v, s.public)
	decoded, e := url.PathUnescape(k)
	return decoded, e == nil && validKey(decoded)
}
func (s *OSS) Put(c context.Context, k string, r io.Reader, n int64, mime string) error {
	if !validKey(k) {
		return domain.Fail(domain.Invalid, "Invalid object name")
	}
	return s.bucket.PutObject(s.prefix+k, r, oss.ContentLength(n), oss.ContentType(mime), oss.WithContext(c))
}
func (s *OSS) Delete(c context.Context, k string) error {
	if !validKey(k) {
		return domain.Fail(domain.Invalid, "Invalid object name")
	}
	return s.bucket.DeleteObject(s.prefix+k, oss.WithContext(c))
}
func (s *OSS) Open(c context.Context, k string) (images.File, error) {
	if !validKey(k) {
		return images.File{}, domain.Fail(domain.Missing, "File not found")
	}
	h, e := s.bucket.GetObjectMeta(s.prefix+k, oss.WithContext(c))
	if e != nil {
		return images.File{}, e
	}
	body, e := s.bucket.GetObject(s.prefix+k, oss.WithContext(c))
	if e != nil {
		return images.File{}, e
	}
	n, _ := strconv.ParseInt(h.Get("Content-Length"), 10, 64)
	return images.File{Body: body, Size: n, ContentType: h.Get("Content-Type")}, nil
}
