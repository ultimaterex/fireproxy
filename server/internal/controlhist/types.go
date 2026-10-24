package controlhist

// Scheme identifiers for control history rows.
const (
	SchemeFirewalla = "firewalla"
	SchemeUnifi     = "unifi"
)

// Action verbs (scheme-local; uniqueness is scheme+action).
const (
	ActionHostRename         = "host.rename"
	ActionHostDNS            = "host.dns"
	ActionHostWOL            = "host.wol"
	ActionHostPolicy         = "host.policy"
	ActionFeatureToggle      = "feature.toggle"
	ActionSpeedtestRun       = "speedtest.run"
	ActionRuleCreate         = "rule.create"
	ActionRulePause          = "rule.pause"
	ActionRuleDelete         = "rule.delete"
	ActionRuleEmergency      = "rule.emergency"
	ActionAlarmIgnore        = "alarm.ignore"
	ActionAlarmIgnoreAll     = "alarm.ignore_all"
	ActionClientRename       = "client.rename"
	ActionDoHResolvers       = "service.doh_resolvers"
	ActionQueueConfig        = "queue.config"
	ActionSafeSearchConfig   = "protection.safe_search_config"
	ActionAdBlockConfig      = "protection.adblock_config"
	ActionDDNSConfig         = "network.ddns_config"
	ActionUsageFeature       = "usage.feature"
	ActionUsagePlan          = "usage.plan"
	ActionQueueRuleConfig    = "queue.rule_config"
	ActionCategoryRuleConfig = "category.rule_config"
	ActionQueueRuleCreate    = "queue.rule_create"
	ActionDNSRecords         = "service.dns_records"
	ActionDNSRecordDelete    = "service.dns_record_delete"
	ActionDNSRecordCreate    = "service.dns_record_create"
	ActionProtectionScope    = "protection.scope"
	ActionRegionRule         = "protection.region_rule"
	ActionAppBlockCreate     = "protection.app_block_create"
)

// Actor kind values stored in control_events.actor_kind.
const (
	ActorUser   = "user"
	ActorSystem = "system"
)

// Result vocabulary for control_events.result.
const (
	ResultOK    = "ok"
	Result400   = "400"
	Result409   = "409"
	ResultBusy  = "busy"
	Result502   = "502"
	ResultError = "error"
)

// Outcome is one control write attempt passed to Recorder.Record.
type Outcome struct {
	Scheme, Action, Target, Summary string
	ActorKind, Actor                string
	Before, After                   map[string]any // After ignored unless Err==nil
	Err                             error
	Skip                            error // optional explicit skip sentinel (module off)
}
