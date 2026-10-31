package collect

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

type failedRestartRedis struct{ *memRedis }

func (r failedRestartRedis) HGet(key, field string) (string, error) {
	if key == "stats:systemd:restart" {
		return "", errors.New("unavailable")
	}
	return r.memRedis.HGet(key, field)
}

func TestDNSRestartObservationDistinguishesZeroAndFailure(t *testing.T) {
	load := filepath.Join(t.TempDir(), "loadavg")
	mustWrite(t, load, "0 0 0 1/1 1\n")
	for _, tc := range []struct {
		name, value     string
		fail, wantKnown bool
		want            int64
	}{
		{"zero", "0", false, true, 0}, {"count", "42", false, true, 42},
		{"missing", "", false, false, 0}, {"malformed", "abc", false, false, 0},
		{"negative", "-1", false, false, 0}, {"error", "", true, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			redis := &memRedis{hget: map[string]map[string]string{"stats:systemd:restart": {"firerouter_dns": tc.value}}}
			var reader RedisReader = redis
			if tc.fail {
				reader = failedRestartRedis{redis}
			}
			c := Collector{ProcLoadPath: load, Redis: reader}
			got, err := c.Collect(time.Unix(1700000000, 0))
			if err != nil || (got.DNSRestartsObserved != nil) != tc.wantKnown {
				t.Fatal(got.DNSRestartsObserved, err)
			}
			if tc.wantKnown && (*got.DNSRestartsObserved != tc.want || got.DNSRestarts != tc.want) {
				t.Fatal(got)
			}
		})
	}
}
