package collect

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"fireproxy/pkg/inventory"
)

type directionFailureRedis struct {
	*memRedis
	failed string
}

func (r directionFailureRedis) HMGet(key string, fields ...string) ([]string, error) {
	if strings.Contains(key, "timedTraffic:"+r.failed+":") {
		return nil, errors.New("synthetic direction unavailable")
	}
	return r.memRedis.HMGet(key, fields...)
}

func TestDeviceTrafficDirectionFailureRetainsOtherObservations(t *testing.T) {
	for _, failed := range []string{"upload", "download"} {
		now := time.Unix(1_700_000_400, 0)
		hour := roundTime(hourSec, now.Unix())
		bucket := strconv.FormatInt(roundTime(hourTTL, hour), 10)
		mac := "02:00:00:00:00:01"
		r := directionFailureRedis{memRedis: &memRedis{hgetall: map[string]map[string]string{}}, failed: failed}
		for _, direction := range []string{"upload", "download"} {
			r.hgetall["timedTraffic:"+direction+":"+mac+":1hour:"+bucket] = map[string]string{strconv.FormatInt(hour, 10): "42"}
		}
		devices := []inventory.Device{{}}
		devices[0].MAC = mac
		c := &Collector{Redis: r}
		c.attachDeviceTraffic(now, devices)
		history := devices[0].Traffic24h
		if history == nil || len(history.Points) != 24 {
			t.Fatal("one failed direction discarded the available history")
		}
		unknown, known := history.Upload, history.Download
		if failed == "download" {
			unknown, known = history.Download, history.Upload
		}
		if unknown != nil || known == nil || *known != 42 {
			t.Fatalf("failed %s became zero or valid observations lost: %+v", failed, history)
		}
	}
}

func TestDeviceTrafficRetainsObservedZeroAndMissingDirections(t *testing.T) {
	now := time.Unix(1_700_000_400, 0)
	hour := roundTime(hourSec, now.Unix())
	bucket := roundTime(hourTTL, hour)
	mac := "02:00:00:00:00:01"
	r := &memRedis{hgetall: map[string]map[string]string{
		"timedTraffic:upload:" + mac + ":1hour:" + strconv.FormatInt(bucket, 10): {strconv.FormatInt(hour, 10): "0", strconv.FormatInt(hour-hourSec, 10): "42"},
	}}
	devices := []inventory.Device{{}, {}}
	devices[0].MAC = mac
	devices[1].MAC = "02:00:00:00:00:02"
	c := &Collector{Redis: r}
	c.attachDeviceTraffic(now, devices)
	history := devices[0].Traffic24h
	if history == nil || history.Upload == nil || *history.Upload != 42 || history.Download != nil || len(history.Points) != 24 {
		t.Fatalf("history: %+v", history)
	}
	last := history.Points[23]
	if last.Upload == nil || *last.Upload != 0 || last.Download != nil {
		t.Fatalf("explicit zero and missing download: %+v", last)
	}
	if history.Points[0].Upload != nil || history.Begin != hour-23*hourSec || history.End != now.Unix() {
		t.Fatal("missing bucket or window fabricated")
	}
	missing := devices[1].Traffic24h
	if missing == nil || missing.Upload != nil || missing.Download != nil {
		t.Fatal("missing device observations must remain unknown instead of scalar zero")
	}
	for _, point := range missing.Points {
		if point.Upload != nil || point.Download != nil {
			t.Fatal("must not reuse another device or network history")
		}
	}
}

func TestDAPCountCoverage(t *testing.T) {
	partial := parseDAP(`{"state":"learning","learnedCount":0}`)
	if partial == nil || !partial.CountCoverage["learned"] || partial.CountCoverage["trusted"] || partial.CountCoverage["blocked"] {
		t.Fatalf("partial: %+v", partial)
	}
	zero := parseDAP(`{"state":"learning","learnedCount":0,"allowedDomains":[],"domainsBlockedByRules":[]}`)
	if zero == nil || !zero.CountCoverage["trusted"] || !zero.CountCoverage["blocked"] || zero.Trusted != 0 || zero.Blocked != 0 {
		t.Fatalf("zero: %+v", zero)
	}
}
