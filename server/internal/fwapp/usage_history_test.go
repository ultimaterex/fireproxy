package fwapp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestStoredUsageCyclesPreserveUnknownEndsAndGaps(t *testing.T) {
	raw := json.RawMessage(`{"wan":[{"ts":1698796800,"stats":{"totalUpload":0,"totalDownload":5,"upload":[[1698796800,0]],"download":[[1698796800,5]],"secret":"SECRET"}},{"ts":1693526400,"stats":{"totalDownload":10}},{"ts":"bad","stats":{}}]}`)
	view, err := parseUsageHistory(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.WANs) != 1 || len(view.WANs[0].Cycles) != 2 || view.WANs[0].Omitted != 1 {
		t.Fatalf("cycles %+v", view)
	}
	for _, cycle := range view.WANs[0].Cycles {
		if cycle.End != nil {
			t.Fatal("end inferred across missing cycles")
		}
	}
	first := view.WANs[0].Cycles[0]
	if first.Upload == nil || *first.Upload != 0 || len(first.Points) != 1 || first.Points[0].Download == nil {
		t.Fatal("reported values lost")
	}
	encoded, _ := json.Marshal(view)
	if strings.Contains(string(encoded), "SECRET") {
		t.Fatal("unallowlisted history payload leaked")
	}
	duplicate := json.RawMessage(`{"wan":[{"ts":1698796800,"stats":{}},{"ts":1698796800,"stats":{}}]}`)
	if _, err := parseUsageHistory(duplicate); err == nil {
		t.Fatal("ambiguous cycles accepted")
	}
	for _, raw := range []string{`null`, `[]`, `{"wan":null}`} {
		if _, err := parseUsageHistory(json.RawMessage(raw)); err == nil {
			t.Fatal("unavailable history shown empty")
		}
	}
}

func TestStoredUsageReadDoesNotRegenerate(t *testing.T) {
	svc, _ := pairedMutateService(t)
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype != MTypeGet || data["item"] != "last12monthlyDataUsageOnWans" || target != "0.0.0.0" {
			t.Fatal("unexpected history operation")
		}
		return json.RawMessage(`{"code":200,"data":{"wan":[]}}`), nil
	})
	view, err := svc.GetUsageHistory(context.Background())
	if err != nil || len(view.WANs) != 1 || view.CapturedAt <= 0 {
		t.Fatalf("view %+v err %v", view, err)
	}
}
