package internal

import (
	"strings"
	"testing"
)

func TestSemVer(t *testing.T) {
	defer func(v string) { VERSION = v }(VERSION)
	for v, want := range map[string]string{
		"0.1.0":           "0.1.0",
		"1.2.3-rc.1":      "1.2.3-rc.1",
		"0.1.0-dev+abc12": "0.1.0-dev+abc12",
		"7262d73-dirty":   "0.0.0-dev",
		"v1.0.0":          "0.0.0-dev",
		"":                "0.0.0-dev",
	} {
		VERSION = v
		if got := SemVer(); got != want {
			t.Errorf("SemVer() with VERSION %q = %q, want %q", v, got, want)
		}
	}
}

func TestBanner(t *testing.T) {
	if b := Banner(); !strings.Contains(b, "VERSION: v"+VERSION) {
		t.Errorf("banner has no version:\n%s", b)
	}
}
