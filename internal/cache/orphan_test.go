package cache

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A crash between CreateTemp and rename leaves a .tmp-* file that Evict skips. The
// startup sweep removes an orphan older than an hour and keeps a fresh temp file.
func TestEvictRemovesOrphanTempFiles(t *testing.T) {
	c, err := NewFS(t.TempDir(), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	c = c.WithRetention(time.Hour, 0)
	shard := filepath.Join(c.root, "ab", "digest")
	if err := os.MkdirAll(shard, 0o755); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(shard, ".tmp-old")
	fresh := filepath.Join(shard, ".tmp-fresh")
	for _, p := range []string{old, fresh} {
		if err := os.WriteFile(p, []byte("partial"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveOrphanTemps(time.Now()); err != nil {
		t.Fatal(err)
	}
	if fileExists(old) {
		t.Fatal("orphan temp file older than an hour survived")
	}
	if !fileExists(fresh) {
		t.Fatal("fresh temp file was removed")
	}
}
