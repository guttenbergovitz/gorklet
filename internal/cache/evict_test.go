package cache

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// putAged stores a 100-byte entry and sets its mtime to now-age.
func putAged(t *testing.T, c *FS, src string, w int, age time.Duration) spec.CacheKey {
	t.Helper()
	k := key(t, src, w)
	if err := c.Put(k, bytes.Repeat([]byte("x"), 100)); err != nil {
		t.Fatal(err)
	}
	_, file := c.path(k)
	when := time.Now().Add(-age)
	if err := os.Chtimes(file, when, when); err != nil {
		t.Fatal(err)
	}
	return k
}

func TestTTLExpiresOnRead(t *testing.T) {
	c, err := NewFS(t.TempDir(), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	c = c.WithRetention(time.Hour, 0)
	k := putAged(t, c, "a.png", 10, 2*time.Hour)

	if _, ok, err := c.Get(k); err != nil || ok {
		t.Fatalf("expired entry must miss: ok=%v err=%v", ok, err)
	}
	if _, file := c.path(k); fileExists(file) {
		t.Fatal("expired entry must be removed on read")
	}
}

func TestEvictRemovesExpiredAndKeepsFresh(t *testing.T) {
	c, err := NewFS(t.TempDir(), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	c = c.WithRetention(time.Hour, 0)
	old := putAged(t, c, "a.png", 10, 2*time.Hour)
	fresh := putAged(t, c, "a.png", 20, 10*time.Minute)

	rep, err := c.Evict(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if rep.ExpiredRemoved != 1 || rep.FreedBytes != 100 || rep.RemainingEntries != 1 {
		t.Fatalf("report: %+v", rep)
	}
	if _, file := c.path(old); fileExists(file) {
		t.Fatal("expired entry survived")
	}
	if _, ok, _ := c.Get(fresh); !ok {
		t.Fatal("fresh entry must stay")
	}
}

func TestEvictBudgetRemovesOldestFirst(t *testing.T) {
	c, err := NewFS(t.TempDir(), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	c = c.WithRetention(0, 150)
	oldest := putAged(t, c, "a.png", 10, 3*time.Hour)
	middle := putAged(t, c, "b.png", 10, 2*time.Hour)
	newest := putAged(t, c, "c.png", 10, time.Hour)

	rep, err := c.Evict(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if rep.EvictedForSize != 2 || rep.RemainingEntries != 1 || rep.RemainingBytes != 100 {
		t.Fatalf("report: %+v", rep)
	}
	for _, k := range []spec.CacheKey{oldest, middle} {
		if _, ok, _ := c.Get(k); ok {
			t.Fatalf("%s should have been evicted", k.SourceDigest[:8])
		}
	}
	if _, ok, _ := c.Get(newest); !ok {
		t.Fatal("newest entry must survive the budget")
	}
}

func TestEvictSkipsHiddenTempAndPrunesDirs(t *testing.T) {
	root := t.TempDir()
	c, err := NewFS(root, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	c = c.WithRetention(time.Hour, 0)
	k := putAged(t, c, "a.png", 10, 2*time.Hour)

	tmp := filepath.Join(root, k.SourceDigest[:2], k.SourceDigest, ".tmp-inflight")
	if err = os.WriteFile(tmp, bytes.Repeat([]byte("y"), 500), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Hour)
	if err = os.Chtimes(tmp, old, old); err != nil {
		t.Fatal(err)
	}

	rep, err := c.Evict(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if rep.ExpiredRemoved != 1 {
		t.Fatalf("report: %+v", rep)
	}
	if !fileExists(tmp) {
		t.Fatal("hidden temp file must not be evicted")
	}
	if !fileExists(filepath.Join(root, k.SourceDigest[:2], k.SourceDigest)) {
		t.Fatal("source dir with a live temp file must not be pruned")
	}
}

func TestEvictPrunesEmptySourceDirs(t *testing.T) {
	root := t.TempDir()
	c, err := NewFS(root, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	c = c.WithRetention(time.Hour, 0)
	k := putAged(t, c, "a.png", 10, 2*time.Hour)

	if _, err = c.Evict(time.Now()); err != nil {
		t.Fatal(err)
	}
	if fileExists(filepath.Join(root, k.SourceDigest[:2])) {
		t.Fatal("empty shard dir should be pruned")
	}
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
