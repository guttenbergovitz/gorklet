package cache

import (
	"os"
	"path/filepath"
	"testing"
)

// Cleanup must remove only shard directories. Foreign files and directories in the
// root, and the render marker, survive, so a shared root is not wiped.
func TestCleanupKeepsForeignContents(t *testing.T) {
	root := t.TempDir()
	c, err := NewFS(root, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite := func(rel string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if werr := os.MkdirAll(filepath.Dir(p), 0o755); werr != nil {
			t.Fatal(werr)
		}
		if werr := os.WriteFile(p, []byte("x"), 0o644); werr != nil {
			t.Fatal(werr)
		}
	}
	mustWrite(filepath.Join("ab", "digest", "variant.png"))
	mustWrite("notes.txt")
	mustWrite(filepath.Join("photos", "holiday.jpg"))
	mustWrite(renderMarker)

	n, err := c.Cleanup()
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("removed %d files, want 1 (the shard entry)", n)
	}
	for _, keep := range []string{"notes.txt", filepath.Join("photos", "holiday.jpg"), renderMarker} {
		if _, err := os.Stat(filepath.Join(root, keep)); err != nil {
			t.Errorf("%s was removed: %v", keep, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "ab")); !os.IsNotExist(err) {
		t.Errorf("shard directory still present: %v", err)
	}
}
