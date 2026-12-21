package plan

import "testing"

func TestNegotiate(t *testing.T) {
	cases := map[string]string{
		"image/webp,image/jpeg":      "webp",
		"image/jpeg;q=0.9,image/png": "png",
		"image/webp;q=0,image/png":   "png",
		"*/*":                        "jpeg",
		"":                           "jpeg",
		"image/avif,image/webp":      "avif",
		"image/png,image/jpeg":       "jpeg", // equal weight: AVIF > WebP > JPEG > PNG
	}
	for accept, want := range cases {
		if got := string(Negotiate(accept, nil)); got != want {
			t.Errorf("Negotiate(%q) = %s, want %s", accept, got, want)
		}
	}
}
