package origin

import (
	"strings"
	"testing"
)

// FuzzValidatePath checks that every accepted path is relative and free of
// traversal, so it can never escape the configured root.
func FuzzValidatePath(f *testing.F) {
	for _, s := range []string{"a.jpg", "dir/a.jpg", "../x", "/etc/passwd", "a\\b", "a//b", "./a", "a\x00b", ""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, rel string) {
		if err := ValidatePath(rel); err != nil {
			return
		}
		if strings.HasPrefix(rel, "/") || strings.Contains(rel, "\\") || strings.Contains(rel, "\x00") {
			t.Fatalf("accepted unsafe path %q", rel)
		}
		for _, seg := range strings.Split(rel, "/") {
			if seg == ".." || seg == "." || seg == "" {
				t.Fatalf("accepted segment %q in %q", seg, rel)
			}
		}
	})
}
