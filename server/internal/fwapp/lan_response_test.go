package fwapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type failedControlBody struct{ sent bool }

func (b *failedControlBody) Read(p []byte) (int, error) {
	if !b.sent {
		b.sent = true
		return copy(p, `{}`), nil
	}
	return 0, errors.New("synthetic read failure")
}
func (*failedControlBody) Close() error { return nil }

func TestLANControlResponseBoundsAndReadErrors(t *testing.T) {
	const limit = 2 << 20
	for _, tc := range []struct {
		name    string
		body    io.ReadCloser
		wantErr bool
	}{
		{"exact limit", io.NopCloser(strings.NewReader(`{}` + strings.Repeat(" ", limit-2))), false},
		{"over limit despite valid prefix", io.NopCloser(strings.NewReader(`{}` + strings.Repeat(" ", limit-1))), true},
		{"read failure after valid prefix", &failedControlBody{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &LANClient{HTTP: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusOK, Body: tc.body, Header: make(http.Header)}, nil
			})}}
			result, err := c.Send(context.Background(), Creds{BoxIP: "127.0.0.1", Gid: "test", SymKey: strings.Repeat("s", 32)}, MTypeGet, nil)
			if (err != nil) != tc.wantErr || (tc.wantErr && result != nil) {
				t.Fatalf("result length %d, error %v", len(result), err)
			}
		})
	}
}
