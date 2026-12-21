package spec

import (
	"errors"
	"net/url"
	"testing"
)

func TestQueryAliasesMatchCanonicalKeys(t *testing.T) {
	base := Spec{Format: JPEG}
	canon, err := Parse(url.Values{"tint": {"1a73e8"}}, base, 16384, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, alias := range []string{"mono", "monochrome"} {
		got, aerr := Parse(url.Values{alias: {"1a73e8"}}, base, 16384, 1)
		if aerr != nil {
			t.Fatalf("%s: %v", alias, aerr)
		}
		if Key("local", "a.png", got) != Key("local", "a.png", canon) {
			t.Errorf("%s must produce the same cache key as tint", alias)
		}
	}
	wm, err := Parse(url.Values{"watermark": {"logo"}}, base, 16384, 1)
	if err != nil {
		t.Fatal(err)
	}
	if wm.Watermark == nil || wm.Watermark.Name != "logo" {
		t.Errorf("watermark alias not applied: %+v", wm.Watermark)
	}
}

func TestAliasAndCanonicalTogetherIsRefused(t *testing.T) {
	_, err := Parse(url.Values{"tint": {"1a73e8"}, "mono": {"1a73e8"}}, Spec{Format: JPEG}, 16384, 1)
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("tint+mono: got %v, want ErrInvalid", err)
	}
	_, err = Parse(url.Values{"mono": {"1a73e8"}, "monochrome": {"1a73e8"}}, Spec{Format: JPEG}, 16384, 1)
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("mono+monochrome: got %v, want ErrInvalid", err)
	}
}
