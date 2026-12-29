package fwapp

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestCategoryCustomDefinitionsAllowlistAndUnknownCounts(t *testing.T) {
	source := json.RawMessage(`{"cc_1":{"name":"Synthetic list","elements":["SECRET.invalid",{"password":"SECRET"}],"token":"SECRET"},"cc_2":{"name":"Empty","elements":[]},"cc_3":{"name":"Unknown","elements":null},"cc_4":{"name":"Bad\nname","elements":"SECRET"},"bad/id":{"name":"Invalid"}}`)
	view := parseCategoryCustomDefinitions(source)
	if view == nil || len(view.Categories) != 4 || view.Invalid != 1 || view.Categories[0].ElementCount == nil || *view.Categories[0].ElementCount != 2 || *view.Categories[1].ElementCount != 0 || view.Categories[2].ElementCount != nil || view.Categories[3].Name != "" || view.Categories[3].ElementCount != nil {
		t.Fatalf("bad metadata: %+v", view)
	}
	raw, _ := json.Marshal(view)
	if strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "elements") {
		t.Fatal("raw category contents escaped")
	}
	for _, raw := range []string{"", "null", "[]", `"unknown"`} {
		if parseCategoryCustomDefinitions(json.RawMessage(raw)) != nil {
			t.Fatal("unknown became empty")
		}
	}
	if v := parseCategoryCustomDefinitions(json.RawMessage(`{}`)); v == nil || len(v.Categories) != 0 {
		t.Fatal("known empty lost")
	}
}
func TestCategoryCustomDefinitionsBoundedAndIntegrated(t *testing.T) {
	entries := map[string]any{}
	for i := 0; i < 520; i++ {
		entries[fmt.Sprintf("cc_%03d", i)] = map[string]any{"name": "Synthetic", "elements": []any{}}
	}
	raw, _ := json.Marshal(entries)
	view := parseCategoryCustomDefinitions(raw)
	if len(view.Categories) != 512 || view.Omitted != 8 {
		t.Fatal("unbounded definitions")
	}
	source, _ := json.Marshal(map[string]any{"policyRules": []any{}, "customizedCategories": entries})
	result, err := parseCategoryControls(source)
	if err != nil || result.CustomDefinitions == nil || len(result.CustomDefinitions.Categories) != 512 {
		t.Fatalf("integration failed %v", err)
	}
}
