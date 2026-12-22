package spec

import (
	"net/url"
	"testing"
)

// FuzzParse checks that arbitrary query strings never panic and that an
// accepted spec always yields a usable cache key.
func FuzzParse(f *testing.F) {
	for _, s := range []string{
		"w=100&h=50&f=webp&fit=cover&g=c", "rot=90&flip=hv&bg=ffffff",
		"q=80&dpr=2&blur=1.5&sharpen=2", "wm=logo&wm_pos=se&wm_opacity=50&wm_scale=20",
		"w=-1", "dpr=NaN", "f=%00", "", "fit=zz&g=%ff",
	} {
		f.Add(s)
	}
	f.Fuzz(func(_ *testing.T, raw string) {
		q, err := url.ParseQuery(raw)
		if err != nil {
			return
		}
		s, err := Parse(q, Spec{}, 4096, 3)
		if err != nil {
			return
		}
		_ = Key("local", "a/b.jpg", s)
	})
}
