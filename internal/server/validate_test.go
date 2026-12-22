package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/cache"
	"github.com/guttenbergovitz/gorklet/internal/config"
	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// Validate is what -check runs. It must not clear the cache, even when the
// stored render marker no longer matches; only a real start does that.
func TestValidateLeavesCacheAlone(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Origins.Local.Root = t.TempDir()
	cfg.Cache.Dir = dir
	cfg.Cache.MaxEntryBytes = 1 << 20

	c, err := cache.NewFS(dir, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	k := spec.Key("local", "a.png", spec.Spec{Format: spec.PNG, W: 10})
	if err := c.Put(k, []byte("kept")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".gorklet-render"), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := Validate(cfg); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if _, ok, _ := c.Get(k); !ok {
		t.Fatal("Validate cleared a cache entry")
	}

	if _, err := New(cfg); err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, ok, _ := c.Get(k); ok {
		t.Fatal("New kept an entry under a stale render marker, want it cleared")
	}
}
