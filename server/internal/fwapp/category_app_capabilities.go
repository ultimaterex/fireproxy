package fwapp

import (
	"encoding/json"
	"regexp"
	"sort"
)

const maxCategoryAppCapabilities = 512

var categoryAppID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,95}$`)

// CategoryAppCapabilities contains explicit flags from normal init appConfs.
// These are cached cloud metadata, not the native category vocabulary, an
// entitlement proof, configured rules, or observed enforcement.
type CategoryAppCapabilities struct {
	Apps    []CategoryAppCapability `json:"apps"`
	Omitted int                     `json:"omitted,omitempty"`
	Invalid int                     `json:"invalid,omitempty"`
}

type CategoryAppCapability struct {
	ID        string `json:"id"`
	ACL       *bool  `json:"acl,omitempty"`
	TimeUsage *bool  `json:"time_usage,omitempty"`
}

func parseCategoryAppCapabilities(raw json.RawMessage) *CategoryAppCapabilities {
	apps := protectionObject(raw)
	if apps == nil {
		return nil
	}
	out := &CategoryAppCapabilities{Apps: []CategoryAppCapability{}}
	ids := make([]string, 0, len(apps))
	for id := range apps {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for index, id := range ids {
		if index >= maxCategoryAppCapabilities {
			out.Omitted++
			continue
		}
		fields := protectionObject(apps[id])
		if !categoryAppID.MatchString(id) || fields == nil {
			out.Invalid++
			continue
		}
		features := protectionObject(fields["features"])
		out.Apps = append(out.Apps, CategoryAppCapability{ID: id, ACL: protectionBool(features["acl"]), TimeUsage: protectionBool(features["timeUsage"])})
	}
	return out
}
