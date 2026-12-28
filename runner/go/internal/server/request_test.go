package server

import (
	"strings"
	"testing"
)

func TestDecodeInvocationRejectsBadBodies(t *testing.T) {
	for _, body := range []string{
		"", "not json", "null", "{}", `{"repo": null}`, `{"repo": 1}`, `{"repo": "../etc"}`,
		`{"repo": "o/n", "extra": 1}`, `{"repo": "o/n"} {}`,
	} {
		if got, err := decodeInvocation(strings.NewReader(body)); err == nil {
			t.Errorf("decodeInvocation(%q) = %v, want an error", body, got)
		}
	}
}
