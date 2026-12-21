package spec

import (
	"net/url"
	"testing"
)

func parse(t *testing.T, raw string) Spec {
	t.Helper()
	q, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Parse(q, Default(), 8192, 100)
	if err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return s
}

// Equivalent requests must share a key; different output must not.
func TestKeyCanonical(t *testing.T) {
	a := parse(t, "w=100&f=jpg")
	a.Format = JPEG
	b := parse(t, "w=100&f=jpeg&filter=")
	b.Format = JPEG
	if Key("local", "x.png", a) != Key("local", "x.png", b) {
		t.Error("jpg and jpeg should share a key")
	}
	c := parse(t, "w=100&f=png&q=10") // q is ignored for png
	c.Format = PNG
	d := parse(t, "w=100&f=png&q=90")
	d.Format = PNG
	if Key("local", "x.png", c) != Key("local", "x.png", d) {
		t.Error("q must not change the key of a lossless format")
	}
	if Key("local", "x.png", a) == Key("local", "y.png", a) {
		t.Error("different source must change the key")
	}
}

func TestTarget(t *testing.T) {
	cases := []struct {
		w, h, ow, oh, tw, th int
	}{
		{0, 0, 40, 20, 40, 20},
		{20, 0, 40, 20, 20, 10},
		{0, 5, 40, 20, 10, 5},
		{30, 7, 40, 20, 30, 7},
		{1, 0, 4000, 1, 1, 1}, // never zero
	}
	for _, c := range cases {
		s := Spec{W: c.w, H: c.h}
		if tw, th := s.Target(c.ow, c.oh); tw != c.tw || th != c.th {
			t.Errorf("w=%d h=%d on %dx%d: got %dx%d want %dx%d", c.w, c.h, c.ow, c.oh, tw, th, c.tw, c.th)
		}
	}
}

func TestResolvedFilter(t *testing.T) {
	if got := (Spec{}).ResolvedFilter(10, 10, 20, 20); got != "catmullrom" {
		t.Errorf("upscale: %s", got)
	}
	if got := (Spec{}).ResolvedFilter(10, 10, 5, 5); got != "lanczos" {
		t.Errorf("downscale: %s", got)
	}
}

func TestParseRejects(t *testing.T) {
	for _, raw := range []string{"w=-1", "w=8193", "q=101", "q=abc", "f=bmp", "filter=sinc"} {
		q, _ := url.ParseQuery(raw)
		if _, err := Parse(q, Default(), 8192, 100); err == nil {
			t.Errorf("%s: want error", raw)
		}
	}
}
