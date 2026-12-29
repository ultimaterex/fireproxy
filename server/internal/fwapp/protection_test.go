package fwapp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const protectionFixture = `{"policy":{"qos":{"state":false,"mode":"adaptive","qdisc":"cake","enableDefaultQosRules":true,"wanConfs":{"wan-two":{"upload":false}}},"app":{"bandwidth":{"upload":"250","download":0,"wanConfs":{"wan-one":{"upload":15,"download":""}}},"family":{"mode":"native","token":"SECRET"}},"adblock":false,"adblock_ext":{"userconfig":{"ads-adv":"on","private":"SECRET"}}},"runtimeFeatures":{"adblock":true,"safe_search":false},"runtimeDynamicFeatures":{"family_protect":"1"},"safeSearchConfig":{"google":"on","youtube":"moderate","private":"SECRET"},"policyRules":[{"pid":"ap","type":"category","action":"block","target":"default_c"},{"pid":"country","type":"country","action":"block","target":"gb","disabled":true},{"pid":"qos","action":"qos"}],"weakPasswordScanResult":{"lastCompletedScanTs":"1700000100","tasks":{"older":{"state":"complete","ts":1699990000,"results":[]},"latest":{"state":"complete","ts":1700000000,"ets":1700000100,"pendingHosts":{},"overlimit":true,"results":[{"host":"SECRET","result":[{"password":"SECRET","username":"SECRET"}]}]}}}}`

func TestProtectionReadCoverageAndAllowlist(t *testing.T) {
	view := parseProtectionInit([]byte(protectionFixture))
	if view == nil || view.Queue == nil {
		t.Fatal("missing settings")
	}
	if view.Queue.Enabled == nil || *view.Queue.Enabled || view.Queue.UploadMbps == nil || *view.Queue.UploadMbps != 250 || view.Queue.DownloadMbps == nil || *view.Queue.DownloadMbps != 0 {
		t.Fatalf("queue %+v", view.Queue)
	}
	if view.Queue.Mode != "adaptive" || view.Queue.Discipline != "cake" || len(view.Queue.WANs) != 2 || view.Queue.WANs[0].ID != "wan-one" || view.Queue.WANs[0].DownloadMbps != nil {
		t.Fatalf("WAN coverage %+v", view.Queue.WANs)
	}
	if view.Controls[0].RuntimeEnabled == nil || !*view.Controls[0].RuntimeEnabled || view.Controls[0].SystemPolicy == nil || *view.Controls[0].SystemPolicy {
		t.Fatal("runtime and system scope conflated")
	}
	if view.Controls[1].SystemPolicy != nil || view.Controls[2].RuntimeEnabled == nil || !*view.Controls[2].RuntimeEnabled {
		t.Fatal("missing override or dynamic state lost")
	}
	if view.AdBlockMode != "strict" || view.FamilyMode != "native" || len(view.SafeSearch) != 2 || view.SafeSearch[1].Mode != "moderate" {
		t.Fatal("mode coverage")
	}
	if view.ActiveProtectRules == nil || *view.ActiveProtectRules != 1 || view.Queue.ReportedRules == nil || *view.Queue.ReportedRules != 1 || len(view.CountryRules) != 1 || view.CountryRules[0].Country != "GB" {
		t.Fatal("reported rules")
	}
	task := view.Scan.Latest
	if task == nil || task.Findings == nil || *task.Findings != 1 || task.PendingHosts == nil || *task.PendingHosts != 0 || task.Truncated == nil || !*task.Truncated {
		t.Fatalf("passive scan %+v", task)
	}
	encoded, _ := json.Marshal(view)
	if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(encoded), "password") || strings.Contains(string(encoded), "username") {
		t.Fatal("raw secret or finding payload escaped allowlist")
	}
}

func TestProtectionUnknownIsNotOffOrZero(t *testing.T) {
	if parseProtectionInit([]byte(`{"unrelated":true}`)) != nil {
		t.Fatal("unavailable data fabricated")
	}
	view := parseProtectionInit([]byte(`{"policy":{"qos":{},"adblock_ext":{"userconfig":{"ads-adv":"unexpected"}}},"safeSearchConfig":{"youtube":"unsupported"},"weakPasswordScanResult":{"tasks":{"latest":{"state":"unknown","results":[{}]}}}}`))
	if view.Queue.Enabled != nil || view.Queue.UploadMbps != nil || view.Queue.Mode != "" || view.AdBlockMode != "" || view.ActiveProtectRules != nil {
		t.Fatal("unknown defaults guessed")
	}
	for _, control := range view.Controls {
		if control.RuntimeEnabled != nil || control.SystemPolicy != nil {
			t.Fatal("unknown control rendered off")
		}
	}
	if view.Scan.Latest.Findings != nil || view.Scan.Latest.State != "" || view.Scan.Latest.Started != nil {
		t.Fatal("unknown scan result guessed")
	}
}

func TestProtectionSafeSearchObjectSystemPolicy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		policy string
		known  bool
		on     bool
	}{
		{"object on", `{"state":true}`, true, true},
		{"object off", `{"state":false}`, true, false},
		{"object null", `{"state":null}`, false, false},
		{"object absent state", `{}`, false, false},
		{"object invalid state", `{"state":"true"}`, false, false},
		{"scalar compatibility", `true`, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := parseProtectionInit([]byte(`{"policy":{"safeSearch":` + tc.policy + `},"runtimeFeatures":{"safe_search":false}}`))
			control := view.Controls[1]
			if control.ID != "safe_search" || control.RuntimeEnabled == nil || *control.RuntimeEnabled {
				t.Fatal("runtime state changed by policy parsing")
			}
			if (control.SystemPolicy != nil) != tc.known || tc.known && *control.SystemPolicy != tc.on {
				t.Fatalf("system policy = %v, want known=%v on=%v", control.SystemPolicy, tc.known, tc.on)
			}
		})
	}
}

func TestProtectionCacheCloneIsolationAndUnpaired(t *testing.T) {
	svc, _ := pairedMutateService(t)
	original := parseProtectionInit([]byte(protectionFixture))
	svc.obsCache.Set(ObservatorySnapshot{Protection: original}, time.Now())
	view, err := svc.GetProtection(context.Background())
	if err != nil || view.Snapshot == nil {
		t.Fatalf("view %+v %v", view, err)
	}
	*view.Snapshot.Queue.UploadMbps = 999
	*view.Snapshot.Controls[0].RuntimeEnabled = false
	*view.Snapshot.Scan.Latest.Findings = 99
	(*view.Snapshot.Scan.Latest.ResultRows)[0].Groups[0].Records = 999
	*(*view.Snapshot.Scan.Latest.ResultRows)[0].FindingRecords = 999
	cached, _, _ := svc.obsCache.Get()
	if *cached.Protection.Queue.UploadMbps != 250 || !*cached.Protection.Controls[0].RuntimeEnabled || *cached.Protection.Scan.Latest.Findings != 1 {
		t.Fatal("response changed shared cache")
	}
	if (*cached.Protection.Scan.Latest.ResultRows)[0].Groups[0].Records != 1 || *(*cached.Protection.Scan.Latest.ResultRows)[0].FindingRecords != 1 {
		t.Fatal("passive result response changed shared cache")
	}
	if err := svc.Unpair(); err != nil {
		t.Fatal(err)
	}
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		t.Fatal("unpaired read contacted router")
		return nil, nil
	})
	view, err = svc.GetProtection(context.Background())
	if err != nil || view.Snapshot != nil || view.Status.Paired {
		t.Fatal("unpaired snapshot leaked")
	}
}
