package cache

import (
	"os"
	"path/filepath"
	"testing"
)

// A changed watermark digest clears the cache; an unchanged one keeps it.
func TestEnsureWatermarksClearsOnlyWhenDigestsChange(t *testing.T) {
	root := t.TempDir()
	c, err := NewFS(root, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if _, werr := c.EnsureWatermarks(map[string]string{"logo": "aa"}); werr != nil {
		t.Fatal(werr)
	}
	variant := filepath.Join(root, "ab", "digest", "variant.png")
	if werr := os.MkdirAll(filepath.Dir(variant), 0o755); werr != nil {
		t.Fatal(werr)
	}
	if werr := os.WriteFile(variant, []byte("x"), 0o644); werr != nil {
		t.Fatal(werr)
	}

	n, werr := c.EnsureWatermarks(map[string]string{"logo": "aa"})
	if werr != nil || n != 0 {
		t.Fatalf("unchanged digests: removed %d, err %v; want 0", n, werr)
	}
	if _, serr := os.Stat(variant); serr != nil {
		t.Fatalf("variant removed with unchanged watermarks: %v", serr)
	}

	n, werr = c.EnsureWatermarks(map[string]string{"logo": "bb"})
	if werr != nil {
		t.Fatal(werr)
	}
	if n != 1 {
		t.Fatalf("changed digest: removed %d, want 1", n)
	}
	if _, serr := os.Stat(variant); !os.IsNotExist(serr) {
		t.Fatalf("variant survived a watermark change: %v", serr)
	}
}
