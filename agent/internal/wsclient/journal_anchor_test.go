package wsclient

import (
	"strings"
	"testing"
)

func TestParseJournalAnchorIsBoundedAndRejectsMalformedOutput(t *testing.T) {
	for _, tc := range []struct {
		raw, want string
		valid     bool
	}{
		{"", "", true},
		{`{"__CURSOR":"s=abc;i=123"}` + "\n", "s=abc;i=123", true},
		{`{"MESSAGE":"secret"}`, "", false},
		{`{"__CURSOR":""}`, "", false},
		{`{"__CURSOR":"secret\nnewline"}`, "", false},
		{`{"__CURSOR":"a"} {"__CURSOR":"b"}`, "", false},
		{`{"__CURSOR":"` + strings.Repeat("x", 8193) + `"}`, "", false},
		{strings.Repeat(" ", maxJournalAnchorBytes+1), "", false},
	} {
		got, err := parseJournalAnchor([]byte(tc.raw))
		if (err == nil) != tc.valid || got != tc.want {
			t.Fatalf("valid=%v length=%d got=%q err=%v", tc.valid, len(tc.raw), got, err)
		}
		if err != nil && strings.Contains(err.Error(), "secret") {
			t.Fatal("raw cursor leaked")
		}
	}
}
