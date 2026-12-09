package config

import (
	"encoding/base64"
	"fmt"
	"net/netip"
	"os"
	"paperplane/core2/internal/redisconn"
	"path/filepath"
	"strconv"
	"time"
)

type Config struct {
	Bind, DatabaseURL, Environment, UploadRoot, TurnstileSecret, TurnstileHostname, ServiceToken string
	JWTSecret                                                                                    []byte
	JWTTTL                                                                                       time.Duration
	MaxConnections                                                                               int32
	MaxUploadBytes                                                                               int64
	TrustedPeers                                                                                 []netip.Addr
	Storage                                                                                      string
	CrawlSecret                                                                                  []byte
	CrawlRedisURL                                                                                string
	CrawlRedisMode                                                                               string
	CrawlCheckpointPath                                                                          string
	FileAuditInterval                                                                            time.Duration
	AnalyticsMediaDatabaseURL                                                                    string
}

func FromEnv() (Config, error) { return Load(os.Getenv) }
func Load(get func(string) string) (Config, error) {
	value := func(k, d string) string {
		v := get(k)
		if v == "" {
			return d
		}
		return v
	}
	c := Config{Bind: value("CORE_BIND", "127.0.0.1:8080"), DatabaseURL: get("CORE_DATABASE_URL"), Environment: value("CORE_ENV", "development"), UploadRoot: get("CORE_UPLOAD_ROOT"), TurnstileSecret: get("LOGIN_TURNSTILE_SECRET"), TurnstileHostname: get("LOGIN_TURNSTILE_HOSTNAME"), ServiceToken: get("PAPERPLANE_INTERNAL_SERVICE_TOKEN"), Storage: get("CORE_STORAGE")}
	c.AnalyticsMediaDatabaseURL = get("CORE_ANALYTICS_MEDIA_DATABASE_URL")
	if c.Environment != "production" && c.Environment != "development" {
		return c, fmt.Errorf("CORE_ENV must be production or development")
	}
	if c.DatabaseURL == "" || c.UploadRoot == "" || len(c.ServiceToken) < 32 || c.TurnstileSecret == "" || c.TurnstileHostname == "" {
		return c, fmt.Errorf("database, upload root, internal service token and login Turnstile settings are required")
	}
	var e error
	c.JWTSecret, e = base64.StdEncoding.DecodeString(get("CORE_JWT_SECRET"))
	if e != nil || len(c.JWTSecret) < 32 {
		return c, fmt.Errorf("CORE_JWT_SECRET must be base64 with at least 32 random bytes")
	}
	same := true
	for _, v := range c.JWTSecret {
		if v != c.JWTSecret[0] {
			same = false
		}
	}
	if same {
		return c, fmt.Errorf("JWT key must contain random bytes")
	}
	c.CrawlSecret, e = base64.StdEncoding.DecodeString(get("CORE_CRAWL_SECRET"))
	if e != nil || len(c.CrawlSecret) < 32 || string(c.CrawlSecret) == string(c.JWTSecret) {
		return c, fmt.Errorf("CORE_CRAWL_SECRET must be an independent base64 key of at least 32 random bytes")
	}
	same = true
	for _, v := range c.CrawlSecret {
		if v != c.CrawlSecret[0] {
			same = false
		}
	}
	if same {
		return c, fmt.Errorf("reader key must contain random bytes")
	}
	c.CrawlRedisURL, e = redisconn.WithPassword(get("CORE_CRAWL_REDIS_URL"), get("READER_REDIS_PASSWORD"))
	if e != nil {
		return c, e
	}
	if e := ValidateRedisURL(c.CrawlRedisURL, c.Environment == "production"); e != nil {
		return c, e
	}
	c.CrawlRedisMode = value("CORE_CRAWL_REDIS_MODE", "standalone")
	if c.Environment == "production" && get("CORE_CRAWL_REDIS_MODE") == "" {
		c.CrawlRedisMode = "sentinel"
	}
	if c.CrawlRedisMode != "standalone" && c.CrawlRedisMode != "sentinel" {
		return c, fmt.Errorf("CORE_CRAWL_REDIS_MODE must be standalone or sentinel")
	}
	if (c.CrawlRedisMode == "sentinel") != redisconn.Sentinel(c.CrawlRedisURL) {
		return c, fmt.Errorf("reader Redis mode and discovery URL disagree")
	}
	c.CrawlCheckpointPath = get("CORE_CRAWL_CHECKPOINT_PATH")
	if c.Environment == "production" && !filepath.IsAbs(c.CrawlCheckpointPath) {
		return c, fmt.Errorf("CORE_CRAWL_CHECKPOINT_PATH must name a shared absolute local checkpoint file")
	}
	ttl, e := time.ParseDuration(value("CORE_JWT_TTL", "24h"))
	if e != nil || ttl < time.Minute || ttl > 7*24*time.Hour {
		return c, fmt.Errorf("CORE_JWT_TTL must be 1m..168h")
	}
	c.JWTTTL = ttl
	c.FileAuditInterval, e = time.ParseDuration(value("CORE_FILE_AUDIT_INTERVAL", "6h"))
	if e != nil || c.FileAuditInterval < 15*time.Minute || c.FileAuditInterval > 24*time.Hour {
		return c, fmt.Errorf("CORE_FILE_AUDIT_INTERVAL must be 15m..24h")
	}

	connections, e := strconv.ParseInt(value("CORE_DB_MAX_CONNECTIONS", "10"), 10, 32)
	if e != nil || connections < 1 || connections > 50 {
		return c, fmt.Errorf("connection pool must be 1..50")
	}
	c.MaxConnections = int32(connections)
	c.MaxUploadBytes, e = strconv.ParseInt(value("CORE_MAX_UPLOAD_BYTES", "104857600"), 10, 64)
	if e != nil || c.MaxUploadBytes < 512 || c.MaxUploadBytes > 104857600 {
		return c, fmt.Errorf("upload limit must be 512..104857600")
	}
	if v := get("CORE_TRUSTED_PROXY_PEERS"); v != "" {
		for _, s := range split(v) {
			a, e := netip.ParseAddr(s)
			if e != nil {
				return c, fmt.Errorf("invalid trusted proxy peer")
			}
			c.TrustedPeers = append(c.TrustedPeers, a.Unmap())
		}
	}
	if c.Environment == "production" {
		if len(c.TrustedPeers) == 0 {
			return c, fmt.Errorf("production requires explicit trusted Nginx peers")
		}
		if len(c.TurnstileSecret) > 1 && (c.TurnstileSecret[:2] == "1x" || c.TurnstileSecret[:2] == "2x" || c.TurnstileSecret[:2] == "3x") {
			return c, fmt.Errorf("production rejects Turnstile test keys")
		}
	}
	if c.Storage != "" && c.Storage != "local" && c.Storage != "oss" {
		return c, fmt.Errorf("CORE_STORAGE must be local or oss")
	}
	return c, nil
}

func ValidateRedisURL(raw string, production bool) error {
	return redisconn.Validate(raw, production)
}
