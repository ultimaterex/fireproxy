package collect

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	pkggeo "fireproxy/pkg/geo"
	"fireproxy/pkg/inventory"
)

const maxDeviceDestinationBytes int64 = 1<<53 - 1

type destinationAccumulator struct {
	row                            inventory.DeviceDestination
	invalidUpload, invalidDownload bool
}

// Use the same requested hourly window as device timedTraffic rather than the
// independently delayed lastsyssumflow pointers used by dashboard rankings.
// The fixed 48 bounded reads do not grow with the device inventory.
func (c *Collector) attachDeviceDestinations(now time.Time, devices []inventory.Device) {
	if c.Redis == nil || len(devices) == 0 {
		return
	}
	endHour := roundTime(hourSec, now.Unix())
	begin := endHour - 23*hourSec
	byDevice := map[string]map[string]*destinationAccumulator{}
	for _, device := range devices {
		if mac := strings.ToUpper(strings.TrimSpace(device.MAC)); mac != "" {
			byDevice[mac] = map[string]*destinationAccumulator{}
		}
	}
	coverage := [2]inventory.DestinationCoverage{}
	for side, direction := range []string{"upload", "download"} {
		status := &coverage[side]
		for ts := begin; ts <= endHour; ts += hourSec {
			key := "syssumflow:" + direction + ":" + strconv.FormatInt(ts, 10) + ":" + strconv.FormatInt(ts+hourSec, 10)
			members, err := c.Redis.ZRevRangeByScore(key, "+inf", "0", 0, 80)
			if err != nil {
				status.Unavailable++
				continue
			}
			status.Read++
			if len(members) == 0 {
				status.EmptyOrMissing++
			}
			if len(members) >= 80 {
				status.LimitReached++
			}
			if len(members) > 80 {
				members = members[:80]
			}
			for _, member := range members {
				if member.Member == "_" && member.Score == 0 {
					continue
				}
				var source struct {
					Device  string `json:"device"`
					Domain  string `json:"domain"`
					DestIP  string `json:"destIP"`
					Country string `json:"country"`
				}
				if len(member.Member) > 8192 || math.IsNaN(member.Score) || math.IsInf(member.Score, 0) || member.Score <= 0 || member.Score > float64(maxDeviceDestinationBytes) || math.Trunc(member.Score) != member.Score || json.Unmarshal([]byte(member.Member), &source) != nil {
					status.Invalid++
					continue
				}
				rows := byDevice[strings.ToUpper(strings.TrimSpace(source.Device))]
				if rows == nil {
					continue
				}
				id := source.Domain
				if id == "" {
					id = source.DestIP
				}
				if id == "" || id == "0.0.0.0" || len(id) > 512 || strings.ContainsAny(id, "\x00\r\n") {
					status.Invalid++
					continue
				}
				acc := rows[id]
				if acc == nil {
					cc := pkggeo.Code(source.Country)
					acc = &destinationAccumulator{row: inventory.DeviceDestination{ID: id, Name: id, Country: cc, Region: countryName(cc)}}
					rows[id] = acc
				}
				value, invalid := &acc.row.Upload, &acc.invalidUpload
				if side == 1 {
					value, invalid = &acc.row.Download, &acc.invalidDownload
				}
				if *invalid {
					continue
				}
				amount := int64(member.Score)
				if *value == nil {
					*value = new(int64)
				}
				if **value > maxDeviceDestinationBytes-amount {
					*invalid = true
					*value = nil
					status.Invalid++
					continue
				}
				**value += amount
			}
		}
	}
	for i := range devices {
		rows := []inventory.DeviceDestination{}
		for _, acc := range byDevice[strings.ToUpper(strings.TrimSpace(devices[i].MAC))] {
			rows = append(rows, acc.row)
		}
		// Compare normalized direction sums without overflowing or claiming an
		// unsafe combined byte total in the serialized sample.
		sort.Slice(rows, func(a, b int) bool {
			score := func(row inventory.DeviceDestination) uint64 {
				var n uint64
				if row.Upload != nil {
					n += uint64(*row.Upload)
				}
				if row.Download != nil {
					n += uint64(*row.Download)
				}
				return n
			}
			left, right := score(rows[a]), score(rows[b])
			if left == right {
				return rows[a].ID < rows[b].ID
			}
			return left > right
		})
		if len(rows) > 8 {
			rows = rows[:8]
		}
		devices[i].Destinations24h = &inventory.DeviceDestinations{Begin: begin, End: now.Unix(), Upload: coverage[0], Download: coverage[1], Rows: rows}
	}
}
