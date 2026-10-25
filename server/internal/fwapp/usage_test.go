package fwapp

import (
	"context"
	"encoding/json"
	"fireproxy/pkg/inventory"
	"strings"
	"testing"
	"time"
)

const usageFixture = `{"wan-a":{"monthlyBeginTs":"1698796800","monthlyEndTs":1701388800,"totalUpload":"0","totalDownload":10,"upload":[[1698796800,0],[1698883200,null],[1698969600,""]],"download":[[1698796800,5],[1698883200,5]],"password":"SECRET"},"wan-b":{"monthlyBeginTs":1699574400,"monthlyEndTs":1702166400,"totalUpload":null,"totalDownload":"","upload":[]}}`

func TestUsageCoverageAndPerWANPeriods(t *testing.T) {
	view, err := parseUsage(json.RawMessage(usageFixture))
	if err != nil {
		t.Fatal(err)
	}
	if len(view.WANs) != 2 {
		t.Fatal("WAN scope lost")
	}
	a, b := view.WANs[0], view.WANs[1]
	if a.Begin == nil || b.Begin == nil || *a.Begin == *b.Begin || a.Upload == nil || *a.Upload != 0 || b.Upload != nil || b.Download != nil {
		t.Fatalf("period/unknown values %+v %+v", a, b)
	}
	if len(a.Points) != 2 || a.Points[0].Upload == nil || *a.Points[0].Upload != 0 || a.Points[1].Upload != nil || len(b.Points) != 0 {
		t.Fatalf("invented day values %+v", a.Points)
	}
	encoded, _ := json.Marshal(view)
	if strings.Contains(string(encoded), "SECRET") {
		t.Fatal("unallowlisted key leaked")
	}
	for _, raw := range []string{`null`, `[]`, `{"wan":null}`, `{"wan":"bad"}`} {
		if _, err := parseUsage(json.RawMessage(raw)); err == nil {
			t.Fatalf("invalid response %s", raw)
		}
	}
	for _, raw := range []string{`null`, `""`, `"  "`, `-1`, `"NaN"`, `{}`, `true`} {
		if n := usageNumber(json.RawMessage(raw)); n != nil {
			t.Fatalf("unknown turned into number %s", raw)
		}
	}
}

func TestUsageRejectsUnsafeByteCountersAndFractionalBucketTimes(t *testing.T) {
	for _, raw := range []string{`9007199254740992`, `"9007199254740993"`, `1e30`} {
		if usageNumber(json.RawMessage(raw)) != nil {
			t.Fatalf("unsafe counter preserved %s", raw)
		}
	}
	if n := usageNumber(json.RawMessage(`9007199254740991`)); n == nil || *n != 9007199254740991 {
		t.Fatal("safe boundary was lost")
	}
	if usageTime(json.RawMessage(`1700000000.5`)) != nil {
		t.Fatal("fractional day timestamp silently truncated")
	}
	view, err := parseUsage(json.RawMessage(`{"wan":{"totalUpload":9007199254740992,"totalDownload":10,"upload":[[1700000000,9007199254740992]],"download":[[1700000000,10]]}}`))
	if err != nil || len(view.WANs) != 1 || view.WANs[0].Upload != nil || view.WANs[0].Download == nil || len(view.WANs[0].Points) != 1 || view.WANs[0].Points[0].Upload != nil || view.WANs[0].Points[0].Download == nil {
		t.Fatalf("unsafe counter became zero or lost valid direction %+v %v", view, err)
	}
}

func TestUsageRejectsDuplicateDirectionBucketsWithoutOverwriting(t *testing.T) {
	for _, raw := range []string{
		`{"wan":{"upload":[[1700000000,1],[1700000000,2]]}}`,
		`{"wan":{"download":[[1700000000,0],[1700000000,0]]}}`,
		`{"wan":{"upload":[[1700000000,null],[1700000000,2]]}}`,
	} {
		if _, err := parseUsage(json.RawMessage(raw)); err == nil {
			t.Fatalf("duplicate silently selected a value: %s", raw)
		}
	}
	view, err := parseUsage(json.RawMessage(`{"wan":{"upload":[[1700000000,0]],"download":[[1700000000,2]]}}`))
	if err != nil || len(view.WANs) != 1 || len(view.WANs[0].Points) != 1 || view.WANs[0].Points[0].Upload == nil || *view.WANs[0].Points[0].Upload != 0 || view.WANs[0].Points[0].Download == nil || *view.WANs[0].Points[0].Download != 2 {
		t.Fatalf("distinct directions no longer join: %+v %v", view, err)
	}
	if _, err := parseUsageHistory(json.RawMessage(`{"wan":[{"ts":1700000000,"stats":{"upload":[[1700000000,1],[1700000000,2]]}}]}`)); err == nil {
		t.Fatal("stored cycles bypassed ambiguity guard")
	}
}

func TestUsageReadOnlyContractAndMetadata(t *testing.T) {
	svc, _ := pairedMutateService(t)
	svc.obsCache.Set(ObservatorySnapshot{Box: &inventory.Box{Timezone: "UTC"}, MonthlyWANs: []inventory.WANUsage{{UUID: "wan-a", Name: "Synthetic WAN"}}}, time.Now())
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype != MTypeGet || data["item"] != "monthlyDataUsageOnWans" || target != "0.0.0.0" {
			t.Fatal("unexpected command")
		}
		return json.RawMessage(`{"code":200,"data":` + usageFixture + `}`), nil
	})
	view, err := svc.GetUsage(context.Background())
	if err != nil || view.Timezone != "UTC" || view.WANs[0].Name != "Synthetic WAN" || view.CapturedAt <= 0 {
		t.Fatalf("view %+v error %v", view, err)
	}
}
