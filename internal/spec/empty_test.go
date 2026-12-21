package spec

import (
	"net/url"
	"testing"
)

// An empty w or h is absent, as in murklet: a preset's width survives it.
func TestParseEmptyDimensionKeepsBase(t *testing.T) {
	base := Spec{W: 30, H: 40}
	q := url.Values{"w": {""}, "h": {""}}
	got, err := Parse(q, base, 8192, 100)
	if err != nil {
		t.Fatal(err)
	}
	if got.W != 30 || got.H != 40 {
		t.Fatalf("empty w/h overrode base: got %dx%d, want 30x40", got.W, got.H)
	}
}

// An explicit 0 still means auto, and a non-empty value still overrides.
func TestParseExplicitDimensionStillApplies(t *testing.T) {
	base := Spec{W: 30, H: 40}
	got, err := Parse(url.Values{"w": {"0"}, "h": {"200"}}, base, 8192, 100)
	if err != nil {
		t.Fatal(err)
	}
	if got.W != 0 || got.H != 200 {
		t.Fatalf("got %dx%d, want 0x200", got.W, got.H)
	}
}
