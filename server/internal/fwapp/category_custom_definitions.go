package fwapp

import (
	"encoding/json"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Definition metadata from normal init; no target/domain elements are exported.
// A definition is not a configured rule or evidence of effective filtering.
type CategoryCustomDefinitions struct {
	Categories []CategoryCustomDefinition `json:"categories"`
	Omitted    int                        `json:"omitted,omitempty"`
	Invalid    int                        `json:"invalid,omitempty"`
}
type CategoryCustomDefinition struct {
	ID           string `json:"id"`
	Name         string `json:"name,omitempty"`
	ElementCount *int   `json:"element_count,omitempty"`
}

func parseCategoryCustomDefinitions(raw json.RawMessage) *CategoryCustomDefinitions {
	fields := protectionObject(raw)
	if fields == nil {
		return nil
	}
	result := &CategoryCustomDefinitions{Categories: []CategoryCustomDefinition{}}
	ids := make([]string, 0, len(fields))
	for id := range fields {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for index, id := range ids {
		if index >= 512 {
			result.Omitted++
			continue
		}
		source := protectionObject(fields[id])
		if !categoryAppID.MatchString(id) || source == nil {
			result.Invalid++
			continue
		}
		entry := CategoryCustomDefinition{ID: id}
		var name string
		if json.Unmarshal(source["name"], &name) == nil && len(name) <= 200 && utf8.ValidString(name) && strings.IndexFunc(name, unicode.IsControl) < 0 {
			entry.Name = name
		}
		var elements []json.RawMessage
		if rawElements, exists := source["elements"]; exists && string(rawElements) != "null" && json.Unmarshal(rawElements, &elements) == nil {
			count := len(elements)
			entry.ElementCount = &count
		}
		result.Categories = append(result.Categories, entry)
	}
	return result
}
