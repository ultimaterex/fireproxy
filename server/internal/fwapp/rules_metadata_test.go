package fwapp

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestRuleQoSAndScheduleMetadata(t *testing.T) {
	raw := []byte(`{"timezone":"America/New_York","policyRules":[{"pid":"q1","action":"qos","type":"dns","target":"synthetic.invalid","priority":2,"qdisc":"cake","rateLimit":"12.5","trafficDirection":"upload","direction":"outbound","cronTime":"0 9 * * 1-5","duration":"3600","expire":"7200","activatedTime":"1700000000","opaque":"SECRET"},{"pid":"q2","action":"qos","type":"ip","target":"192.0.2.1","priority":"0","rateLimit":0,"duration":null,"expire":"invalid"},{"pid":"q3","action":"qos","type":"ip","target":"192.0.2.2","priority":null,"rateLimit":-1}]}`)
	snap, err := ParseInitRules(raw)
	if err != nil {
		t.Fatal(err)
	}
	first := snap.Rules[0]
	if first.Section != RuleSectionOther || first.Priority == nil || *first.Priority != 2 || first.RateLimitMbps == nil || *first.RateLimitMbps != 12.5 || first.QueueDiscipline != "cake" || first.TrafficDirection != "upload" || first.Direction != "outbound" {
		t.Fatalf("QoS metadata %+v", first)
	}
	if first.CronTime != "0 9 * * 1-5" || first.ScheduleTimezone != "America/New_York" || first.DurationSeconds == nil || *first.DurationSeconds != 3600 || first.ExpireSeconds == nil || *first.ExpireSeconds != 7200 || first.ActivatedTime != "1700000000" {
		t.Fatalf("schedule metadata %+v", first)
	}
	second, third := snap.Rules[1], snap.Rules[2]
	if second.Priority == nil || *second.Priority != 0 || second.RateLimitMbps == nil || *second.RateLimitMbps != 0 || second.DurationSeconds != nil || second.ExpireSeconds != nil || third.Priority != nil || third.RateLimitMbps != nil {
		t.Fatal("zero, missing and invalid metadata conflated")
	}
	encoded, _ := json.Marshal(first)
	if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(encoded), "opaque") {
		t.Fatal("unallowlisted field exposed")
	}
	var cache RulesCache
	cache.Set(snap, time.Now())
	copy, _, _ := cache.Get()
	*copy.Rules[0].Priority = 6
	*copy.Rules[0].RateLimitMbps = 200
	*copy.Rules[0].DurationSeconds = 1
	*copy.Rules[0].ExpireSeconds = 2
	cached, _, _ := cache.Get()
	if *cached.Rules[0].Priority != 2 || *cached.Rules[0].RateLimitMbps != 12.5 || *cached.Rules[0].DurationSeconds != 3600 || *cached.Rules[0].ExpireSeconds != 7200 {
		t.Fatal("mutable metadata escaped cache clone")
	}
}
