package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestDNSDeleteExactPolicyAnd404Readback(t *testing.T) {
	for _, action := range []string{"address", "resolve"} {
		t.Run(action, func(t *testing.T) {
			svc, row, _ := dnsRecordsTestService(t)
			row["action"] = action
			deleted := false
			writes := 0
			gets := 0
			row["alarmMessage"] = "derived message"
			row["alarmTimestamp"] = 1700000000
			svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
				if target != "0.0.0.0" {
					t.Fatal("wrong target")
				}
				if mtype == MTypeGet {
					gets++
					if data["item"] != "policy" || data["value"].(map[string]any)["pid"] != "42" {
						t.Fatal("wrong exact getter")
					}
					if deleted {
						return json.RawMessage(`{"code":404,"data":{"pid":"42"}}`), nil
					}
					copy := map[string]any{}
					for k, v := range row {
						if k != "alarmMessage" && k != "alarmTimestamp" {
							copy[k] = v
						}
					}
					return queueRuleFixture(copy), nil
				}
				if mtype != MTypeCmd || data["item"] != "policy:delete" || len(data["value"].(map[string]any)) != 1 || data["value"].(map[string]any)["policyID"] != "42" {
					t.Fatal("wrong removal payload")
				}
				writes++
				deleted = true
				return queueRuleFixture(map[string]any{"pid": "42", "deleted": true}), nil
			})
			view, err := svc.GetDNSRecords(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			result, err := svc.DeleteDNSRecord(context.Background(), "42", view.Records[0].Revision)
			if err != nil || !result.Deleted || !result.Attempted || writes != 1 || gets != 2 {
				t.Fatalf("remove %+v %v", result, err)
			}
			if row["future"].(map[string]any)["private"] != "SECRET" {
				t.Fatal("unrelated metadata changed")
			}
		})
	}
}
func TestDNSDeleteRejectsStaleReadonlyAndExactMismatch(t *testing.T) {
	for _, mode := range []string{"stale", "managed", "unsupported-resolver", "changed-exact"} {
		t.Run(mode, func(t *testing.T) {
			svc, row, _ := dnsRecordsTestService(t)
			view, _ := svc.GetDNSRecords(context.Background())
			revision := view.Records[0].Revision
			if mode == "stale" {
				row["resolver"] = "192.0.2.11"
			}
			if mode == "managed" {
				row["method"] = "auto"
			}
			if mode == "unsupported-resolver" {
				row["action"] = "resolve"
				row["resolver"] = "https://secret:password@dns.invalid/query"
			}
			if mode != "stale" {
				view, _ = svc.GetDNSRecords(context.Background())
				revision = view.Records[0].Revision
			}
			calls := 0
			svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, _ map[string]any, _ string) (json.RawMessage, error) {
				calls++
				if mtype != MTypeGet {
					t.Fatal("unsafe removal attempted")
				}
				return queueRuleFixture(map[string]any{"pid": "42", "type": "dns", "action": "address", "target": "different.invalid", "resolver": "192.0.2.10"}), nil
			})
			result, err := svc.DeleteDNSRecord(context.Background(), "42", revision)
			if err == nil || result.Attempted || result.Deleted {
				t.Fatal("unsafe removal passed")
			}
			if mode != "changed-exact" && calls != 0 {
				t.Fatal("invalid preflight called source")
			}
		})
	}
}
func TestDNSDeleteUncertaintyNeverRetriesOrUsesListAbsence(t *testing.T) {
	for _, action := range []string{"address", "resolve"} {
		t.Run(action, func(t *testing.T) {
			for _, mode := range []string{"transport", "missing-ack", "still-present", "read-error", "unknown-code"} {
				t.Run(mode, func(t *testing.T) {
					svc, row, _ := dnsRecordsTestService(t)
					row["action"] = action
					view, _ := svc.GetDNSRecords(context.Background())
					writes := 0
					svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, _ map[string]any, _ string) (json.RawMessage, error) {
						if mtype == MTypeGet {
							if writes == 0 {
								return queueRuleFixture(row), nil
							}
							if mode == "read-error" {
								return nil, errors.New("PRIVATE")
							}
							if mode == "unknown-code" {
								return json.RawMessage(`{"code":500}`), nil
							}
							return queueRuleFixture(row), nil
						}
						writes++
						if mode == "transport" {
							return nil, errors.New("PRIVATE")
						}
						if mode == "missing-ack" {
							return json.RawMessage(`{"code":200}`), nil
						}
						return queueRuleFixture(map[string]any{"pid": "42", "deleted": true}), nil
					})
					result, err := svc.DeleteDNSRecord(context.Background(), "42", view.Records[0].Revision)
					if !errors.Is(err, ErrDNSDeleteUncertain) || result.Deleted || !result.Attempted || writes != 1 {
						t.Fatal("uncertain removal confirmed or retried", err)
					}
				})
			}
		})
	}
}
