// Package redisconn owns connection discovery only; never risk decisions.
package redisconn

import (
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

func Sentinel(raw string) bool { return strings.HasPrefix(raw, "redis+sentinel://") }

// Credentials stay separate from generated deployment endpoints. URL encoding
// happens exactly once here, so changing topology cannot leave an old address
// or require operators to manually escape a base64 password.
func WithPassword(endpoint, password string) (string, error) {
	u, e := url.Parse(endpoint)
	if e != nil || u.User != nil {
		return "", fmt.Errorf("Redis endpoint must omit credentials; use READER_REDIS_PASSWORD")
	}
	if password != "" {
		u.User = url.UserPassword("", password)
	}
	return u.String(), nil
}

func Validate(raw string, production bool) error {
	u, e := url.Parse(raw)
	if e != nil || u.Hostname() == "" || u.Fragment != "" || (u.Path != "" && u.Path != "/0") {
		return fmt.Errorf("reader Redis requires a dedicated DB 0")
	}
	password, _ := u.User.Password()
	if production && len(password) < 32 {
		return fmt.Errorf("production reader Redis requires a private password of at least 32 bytes")
	}
	switch u.Scheme {
	case "redis", "rediss":
		if u.RawQuery != "" {
			return fmt.Errorf("direct Redis query options are forbidden")
		}
	case "redis+sentinel":
		q := u.Query()
		if len(q) != 2 || len(q["master_name"]) != 1 || q.Get("master_name") != "paperplane-reader" || len(q["addr"]) != 2 {
			return fmt.Errorf("Sentinel requires three addresses and master_name=paperplane-reader")
		}
		seen := map[string]bool{}
		for _, a := range append([]string{u.Host}, q["addr"]...) {
			h, p, e := net.SplitHostPort(a)
			if e != nil || h == "" || p != "26379" || seen[a] {
				return fmt.Errorf("invalid or repeated Sentinel address")
			}
			seen[a] = true
		}
		if len(password) < 32 {
			return fmt.Errorf("Sentinel password must have at least 32 bytes")
		}
	default:
		return fmt.Errorf("unsupported reader Redis scheme")
	}
	return nil
}

func New(raw string) (*redis.Client, error) {
	if e := Validate(raw, false); e != nil {
		return nil, e
	}
	if Sentinel(raw) {
		u, _ := url.Parse(raw)
		u.Scheme = "redis"
		o, e := redis.ParseFailoverURL(u.String())
		if e != nil {
			return nil, fmt.Errorf("invalid Sentinel configuration")
		}
		o.Password = o.SentinelPassword
		o.Username = o.SentinelUsername
		o.MaxRetries = -1
		o.DialTimeout = time.Second
		o.ReadTimeout = time.Second
		o.WriteTimeout = time.Second
		o.PoolTimeout = time.Second
		o.ContextTimeoutEnabled = true
		o.PoolSize = 32
		o.MaxActiveConns = 32
		return redis.NewFailoverClient(o), nil
	}
	o, e := redis.ParseURL(raw)
	if e != nil {
		return nil, fmt.Errorf("invalid Redis configuration")
	}
	o.MaxRetries = -1
	o.DialTimeout = time.Second
	o.ReadTimeout = time.Second
	o.WriteTimeout = time.Second
	o.PoolTimeout = time.Second
	o.ContextTimeoutEnabled = true
	o.PoolSize = 32
	o.MaxActiveConns = 32
	return redis.NewClient(o), nil
}
