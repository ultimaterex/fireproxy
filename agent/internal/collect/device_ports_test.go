package collect

import (
	"testing"
	"time"
)

func TestCollectSavedDevicePorts(t *testing.T) {
	r := &memRedis{hgetall: map[string]map[string]string{"host:mac:02:00:00:00:00:01": {"mac": "02:00:00:00:00:01", "openports": `{"tcp":[443],"lastActiveTimestamp":1700000000,"password":"SECRET"}`}}}
	c := Collector{Redis: r}
	devices, err := c.collectDevices(time.Unix(1700000001, 0))
	if err != nil || len(devices) != 1 || devices[0].Ports == nil || devices[0].Ports.Protocols[0].Ports[0] != 443 {
		t.Fatalf("saved host metadata missing: %+v %v", devices, err)
	}
}
