package fwapp

import "encoding/json"

// MSPReported contains only allowlisted cached fields observed in router init.
// Their freshness, aggregation period and operational semantics are unreported.
type MSPReported struct {
	Create     *float64        `json:"create,omitempty"`
	Ignore     *float64        `json:"ignore,omitempty"`
	Review     *float64        `json:"review,omitempty"`
	FireAI     *bool           `json:"fire_ai,omitempty"`
	AlarmApply []MSPAlarmApply `json:"alarm_apply"`
}
type MSPAlarmApply struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

func parseMSPReported(raw json.RawMessage) *MSPReported {
	root := protectionObject(raw)
	if root == nil {
		return nil
	}
	counts := protectionObject(root["alarmSummary"])
	features := protectionObject(root["features"])
	apply := protectionObject(protectionObject(protectionObject(root["config"])["alarms"])["apply"])
	out := &MSPReported{Create: adBlockCount(counts["create"]), Ignore: adBlockCount(counts["ignore"]), Review: adBlockCount(counts["review"]), FireAI: protectionBool(features["fireAI"]), AlarmApply: []MSPAlarmApply{}}
	for _, id := range []string{"default", "large_upload", "intel", "bro_notice", "suricata_notice"} {
		entry := protectionObject(apply[id])
		state := protectionEnum(entry["state"], "ready", "pending")
		if state != "" {
			out.AlarmApply = append(out.AlarmApply, MSPAlarmApply{ID: id, State: state})
		}
	}
	return out
}
