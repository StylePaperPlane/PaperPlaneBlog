package redisconn

import (
	"net/url"
	"testing"
)

const sentinelURL = "redis+sentinel://:independent-redis-password-32bytes@172.30.99.11:26379/0?addr=172.30.99.12:26379&addr=172.30.99.13:26379&master_name=paperplane-reader"

func TestStrictConnectionConfiguration(t *testing.T) {
	if e := Validate(sentinelURL, true); e != nil {
		t.Fatal(e)
	}
	c, e := New(sentinelURL)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if c.Options().MaxRetries != 0 {
		t.Fatal("ambiguous write retries enabled")
	}
	for _, raw := range []string{sentinelURL + "&replica_only=true", sentinelURL + "&max_retries=4", sentinelURL + "&addr=extra:26379", "redis+sentinel://:short@x:26379/0?addr=y:26379&addr=z:26379&master_name=paperplane-reader", "redis://:private@localhost/1", "redis://:private@localhost/0?skip_verify=true"} {
		if Validate(raw, true) == nil {
			t.Fatal("accepted unsafe connection", raw)
		}
	}
}

func TestPasswordIsEncodedOnceAndEndpointCannotContainCredentials(t *testing.T) {
	password := "base64-like-password-32bytes+/="
	raw, e := WithPassword("redis://localhost:6379/0", password)
	if e != nil {
		t.Fatal(e)
	}
	u, e := url.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	got, _ := u.User.Password()
	if got != password {
		t.Fatal("password changed during URL encoding")
	}
	if _, e = WithPassword(raw, password); e == nil {
		t.Fatal("ambiguous duplicate credentials allowed")
	}
}
