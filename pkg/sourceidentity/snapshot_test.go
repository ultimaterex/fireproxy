package sourceidentity

import (
	"context"
	"strings"
	"testing"
	"time"
)

type fakeReader struct {
	raw Raw
	err error
}

func (f fakeReader) Read(context.Context) (Raw, error) { return f.raw, f.err }

func TestCaptureOpaqueIdentityAndExplicitMissingStates(t *testing.T) {
	now := time.Unix(1800000000, 0)
	for _, tt := range []struct {
		name  string
		raw   Raw
		state string
	}{
		{"missing", Raw{}, "missing"}, {"empty", Raw{Present: true}, "invalid"},
		{"oversized", Raw{Present: true, Size: 257}, "overflow"},
		{"reported", Raw{Present: true, Size: 3, Value: " Ab"}, "reported"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Capture(context.Background(), fakeReader{raw: tt.raw}, now)
			if err != nil || got.State != tt.state || got.Validate() != nil {
				t.Fatalf("%+v %v", got, err)
			}
			if tt.state != "reported" && got.Digest != "" {
				t.Fatal("unexpected digest")
			}
		})
	}
	a, _ := Digest(" Ab")
	b, _ := Digest("ab")
	if a == b {
		t.Fatal("opaque identifiers were normalized")
	}
	if _, err := Capture(context.Background(), fakeReader{raw: Raw{Present: true, Size: 257, Value: strings.Repeat("x", 257)}}, now); err == nil {
		t.Fatal("oversize payload accepted")
	}
}
