package collect

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"fireproxy/pkg/inventory"
)

type destinationRedis struct {
	*memRedis
	keys []string
	fail string
}

func (r *destinationRedis) ZRevRangeByScore(key, max, min string, offset, count int64) ([]ZMember, error) {
	r.keys = append(r.keys, key)
	if count != 80 || offset != 0 || max != "+inf" || min != "0" {
		return nil, errors.New("unexpected unbounded query")
	}
	if r.fail != "" && strings.Contains(key, r.fail) {
		return nil, errors.New("synthetic unavailable aggregate")
	}
	return r.memRedis.ZRevRangeByScore(key, max, min, offset, count)
}
func destinationKey(direction string, ts int64) string {
	return "syssumflow:" + direction + ":" + strconv.FormatInt(ts, 10) + ":" + strconv.FormatInt(ts+hourSec, 10)
}
func destinationDevices() []inventory.Device {
	devices := make([]inventory.Device, 2)
	devices[0].MAC = "02:00:00:00:00:01"
	devices[1].MAC = "02:00:00:00:00:02"
	return devices
}

const destinationMember = `{"device":"02:00:00:00:00:01","domain":"synthetic.example","country":"NL"}`

func TestDeviceDestinationsMatchTrafficWindowWithoutLatestPointer(t *testing.T) {
	now := time.Unix(1700000400, 0)
	hour := roundTime(hourSec, now.Unix())
	r := &destinationRedis{memRedis: &memRedis{zrev: map[string][]ZMember{
		destinationKey("upload", hour):           {{Member: destinationMember, Score: 42}},
		destinationKey("download", hour-hourSec): {{Member: destinationMember, Score: 100}},
		"syssumflow:upload:1:2":                  {{Member: destinationMember, Score: 99999}},
	}, gets: map[string]string{"lastsyssumflow:upload": "syssumflow:upload:1:2"}}}
	devices := destinationDevices()
	c := &Collector{Redis: r}
	c.attachDeviceTraffic(now, devices)
	c.attachDeviceDestinations(now, devices)
	sample := devices[0].Destinations24h
	if sample == nil || sample.Begin != devices[0].Traffic24h.Begin || sample.End != devices[0].Traffic24h.End || len(r.keys) != 48 || len(sample.Rows) != 1 {
		t.Fatalf("window/read bound %+v (%d reads)", sample, len(r.keys))
	}
	if *sample.Rows[0].Upload != 42 || *sample.Rows[0].Download != 100 || sample.Upload.Read != 24 || sample.Upload.EmptyOrMissing != 23 {
		t.Fatalf("wrong observations %+v", sample)
	}
	if other := devices[1].Destinations24h; other == nil || len(other.Rows) != 0 {
		t.Fatal("another device inherited destination observations")
	}
	for _, key := range r.keys {
		if key == "syssumflow:upload:1:2" {
			t.Fatal("used independently delayed latest pointer")
		}
	}
}

func TestDeviceDestinationReadFailureRetainsOtherDirectionAndUnknown(t *testing.T) {
	now := time.Unix(1700000400, 0)
	hour := roundTime(hourSec, now.Unix())
	r := &destinationRedis{memRedis: &memRedis{zrev: map[string][]ZMember{destinationKey("upload", hour): {{Member: destinationMember, Score: 42}}}}, fail: "syssumflow:download:"}
	devices := destinationDevices()
	(&Collector{Redis: r}).attachDeviceDestinations(now, devices)
	sample := devices[0].Destinations24h
	if sample.Download.Unavailable != 24 || sample.Download.Read != 0 || len(sample.Rows) != 1 || sample.Rows[0].Download != nil || sample.Rows[0].Upload == nil {
		t.Fatalf("unknown was zero or other direction discarded: %+v", sample)
	}
}

func TestDeviceDestinationsBoundRowsAndRejectUnsafeScores(t *testing.T) {
	now := time.Unix(1700000400, 0)
	hour := roundTime(hourSec, now.Unix())
	members := []ZMember{}
	for i := 0; i < 81; i++ {
		members = append(members, ZMember{Member: `{"device":"02:00:00:00:00:01","domain":"d` + strconv.Itoa(i) + `.example"}`, Score: float64(i + 1)})
	}
	r := &destinationRedis{memRedis: &memRedis{zrev: map[string][]ZMember{
		destinationKey("upload", hour):   members,
		destinationKey("download", hour): {{Member: destinationMember, Score: math.NaN()}, {Member: destinationMember, Score: math.Inf(1)}, {Member: destinationMember, Score: 1.5}, {Member: destinationMember, Score: -1}, {Member: destinationMember, Score: float64(maxDeviceDestinationBytes) + 1}},
	}}}
	devices := destinationDevices()
	(&Collector{Redis: r}).attachDeviceDestinations(now, devices)
	sample := devices[0].Destinations24h
	if len(sample.Rows) != 8 || sample.Upload.LimitReached != 1 || sample.Download.Invalid != 5 {
		t.Fatalf("missing bounds %+v", sample)
	}
	if sample.Rows[0].Name != "d79.example" || sample.Rows[0].Download != nil {
		t.Fatalf("unbounded row or fabricated direction %+v", sample.Rows[0])
	}
}

func TestDeviceDestinationOverflowRemainsUnknown(t *testing.T) {
	now := time.Unix(1700000400, 0)
	hour := roundTime(hourSec, now.Unix())
	r := &destinationRedis{memRedis: &memRedis{zrev: map[string][]ZMember{
		destinationKey("upload", hour):         {{Member: destinationMember, Score: float64(maxDeviceDestinationBytes)}},
		destinationKey("upload", hour-hourSec): {{Member: destinationMember, Score: 1}},
		destinationKey("download", hour):       {{Member: destinationMember, Score: 5}},
	}}}
	devices := destinationDevices()
	(&Collector{Redis: r}).attachDeviceDestinations(now, devices)
	sample := devices[0].Destinations24h
	if len(sample.Rows) != 1 || sample.Rows[0].Upload != nil || sample.Rows[0].Download == nil || *sample.Rows[0].Download != 5 || sample.Upload.Invalid != 1 {
		t.Fatalf("unsafe sum became observed number %+v", sample)
	}
}
