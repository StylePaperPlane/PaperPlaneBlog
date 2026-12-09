package config

import (
	"encoding/base64"
	"path/filepath"
	"testing"
)

func TestProductionConfigFailsClosed(t *testing.T) {
	values := map[string]string{"CORE_ENV": "production", "CORE_DATABASE_URL": "postgres://test:private@localhost/core2_check", "CORE_UPLOAD_ROOT": t.TempDir(), "CORE_JWT_SECRET": base64.StdEncoding.EncodeToString([]byte("a-random-deployment-secret-with-32bytes")), "PAPERPLANE_INTERNAL_SERVICE_TOKEN": "a-long-internal-service-token-for-tests", "LOGIN_TURNSTILE_SECRET": "real-shaped-secret", "LOGIN_TURNSTILE_HOSTNAME": "blog.example", "CORE_TRUSTED_PROXY_PEERS": "172.30.98.2"}
	values["CORE_CRAWL_CHECKPOINT_PATH"] = filepath.Join(t.TempDir(), "state.json")
	get := func(k string) string { return values[k] }
	values["CORE_CRAWL_SECRET"] = base64.StdEncoding.EncodeToString([]byte("independent-reader-test-key-random-32bytes"))
	values["READER_REDIS_PASSWORD"] = "independent-redis-password-32bytes"
	const sentinel = "redis+sentinel://172.30.99.11:26379/0?addr=172.30.99.12:26379&addr=172.30.99.13:26379&master_name=paperplane-reader"
	values["CORE_CRAWL_REDIS_URL"] = sentinel
	if _, e := Load(get); e != nil {
		t.Fatal(e)
	}
	for _, key := range []string{"CORE_DATABASE_URL", "CORE_JWT_SECRET", "CORE_CRAWL_SECRET", "CORE_CRAWL_REDIS_URL", "CORE_CRAWL_CHECKPOINT_PATH", "READER_REDIS_PASSWORD", "CORE_TRUSTED_PROXY_PEERS", "LOGIN_TURNSTILE_SECRET"} {
		original := values[key]
		delete(values, key)
		if _, e := Load(get); e == nil {
			t.Errorf("accepted missing %s", key)
		}
		values[key] = original
	}
	values["LOGIN_TURNSTILE_SECRET"] = "1x0000000000000000000000000000000AA"
	if _, e := Load(get); e == nil {
		t.Fatal("test secret accepted in production")
	}
	values["LOGIN_TURNSTILE_SECRET"] = "real-shaped-secret"
	values["READER_REDIS_PASSWORD"] = ""
	values["CORE_CRAWL_REDIS_URL"] = "redis://localhost:6379/0"
	if _, e := Load(get); e == nil {
		t.Fatal("unauthenticated Redis allowed in production")
	}
	values["READER_REDIS_PASSWORD"] = "independent-redis-password-32bytes"
	values["CORE_CRAWL_REDIS_URL"] = "redis://localhost:6379/0"
	if _, e := Load(get); e == nil {
		t.Fatal("mode and discovery URL mismatch accepted")
	}
	values["CORE_CRAWL_REDIS_MODE"] = "standalone"
	if _, e := Load(get); e != nil {
		t.Fatal("explicit production standalone rejected", e)
	}
	values["CORE_CRAWL_REDIS_URL"] = sentinel
	if _, e := Load(get); e == nil {
		t.Fatal("standalone accepted Sentinel URL")
	}
	values["CORE_CRAWL_REDIS_MODE"] = "sentinel"
	values["CORE_CRAWL_SECRET"] = values["CORE_JWT_SECRET"]
	if _, e := Load(get); e == nil {
		t.Fatal("login signing key reused for anonymous cookies")
	}
}
