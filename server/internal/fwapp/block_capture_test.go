package fwapp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestBlockCaptureFixedReadAndPairing(t *testing.T) {
	svc, _ := pairedMutateService(t)
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype != MTypeGet || data["item"] != "blockStats" || target != "0.0.0.0" {
			t.Fatal("wrong request")
		}
		v := data["value"].(map[string]any)
		begin := v["begin"].(int64)
		end := v["end"].(int64)
		if end-begin != 86400 {
			t.Fatal("wrong range")
		}
		return json.RawMessage(`{"code":200,"data":{"blockStats":[]}}`), nil
	})
	v, err := svc.GetBlockCapture(context.Background())
	if err != nil || v.End-v.Begin != 86400 || v.Buckets == nil {
		t.Fatal(v, err)
	}
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		svc.Unpair()
		return json.RawMessage(`{"code":200,"data":{"blockStats":[]}}`), nil
	})
	if _, err = svc.GetBlockCapture(context.Background()); err == nil {
		t.Fatal("stale pairing accepted")
	}
}
func TestBlockCaptureExcludesInvalidAndPrivateFields(t *testing.T) {
	raw := json.RawMessage(`{"blockStats":[{"ts":1700000000,"du":86400,"blockStats":[{"key":"block::country","records":[{"device":"02:00:00:00:00:01","dest":"example.test","cnt":3,"token":"SECRET"},{"device":"bad","dest":"SECRET"}]},{"key":"unsupported","records":[]}]}]}`)
	v, err := parseBlockCapture(raw, 1699990000, 1700010000)
	if err != nil || len(v.Buckets) != 1 || len(v.Buckets[0].Entries) != 1 || v.Omitted != 1 {
		t.Fatal(v, err)
	}
	e := v.Buckets[0].Entries[0]
	if len(e.Records) != 1 || e.Omitted != 1 || e.SourceRecords != 2 {
		t.Fatal(e)
	}
	b, _ := json.Marshal(v)
	if strings.Contains(string(b), "SECRET") {
		t.Fatal("sensitive extra leaked")
	}
	for _, bad := range []string{`null`, `[]`, `{}`, `{"blockStats":null}`} {
		if _, err := parseBlockCapture(json.RawMessage(bad), 1, 2); err == nil {
			t.Fatal("malformed accepted")
		}
	}
}

func TestBlockCaptureCapsReturnedRecordsAndReportsOmissions(t *testing.T) {
	rows := make([]map[string]any, 400)
	for i := range rows {
		rows[i] = map[string]any{"device": "02:00:00:00:00:01", "dest": "example.test", "cnt": 1}
	}
	buckets := make([]map[string]any, 3)
	for i := range buckets {
		buckets[i] = map[string]any{"ts": 1700000000 + i, "du": 3600, "blockStats": []any{map[string]any{"key": "block::country", "records": rows}}}
	}
	raw, _ := json.Marshal(map[string]any{"blockStats": buckets})
	v, err := parseBlockCapture(raw, 1699999999, 1700003600)
	if err != nil || len(v.Buckets) != 3 {
		t.Fatal(v, err)
	}
	n, omitted := 0, 0
	for _, bucket := range v.Buckets {
		for _, e := range bucket.Entries {
			n += len(e.Records)
			omitted += e.Omitted
		}
	}
	if n != 1000 || omitted != 200 {
		t.Fatalf("records %d omitted %d", n, omitted)
	}
}

func TestBlockCaptureOmitsFractionalBucketTime(t *testing.T) {
	v, err := parseBlockCapture(json.RawMessage(`{"blockStats":[{"ts":1700000000.5,"du":3600,"blockStats":[]}]}`), 1699999999, 1700003600)
	if err != nil || len(v.Buckets) != 0 || v.Omitted != 1 {
		t.Fatal(v, err)
	}
}
