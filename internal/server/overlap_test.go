package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/config"
)

// Cleanup removes every two-hex-digit directory under cache.dir. If the cache
// shares a folder with the local origin, that deletes source files, so the
// server refuses to start.
func TestCacheDirMustNotOverlapLocalOrigin(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "cache")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"same":    root,
		"inside":  sub,
		"parent":  filepath.Dir(root),
		"symlink": alias,
	}
	for name, dir := range cases {
		cfg := config.Default()
		cfg.Origins.Local.Root = root
		cfg.Cache.Dir = dir
		if err := Validate(cfg); err == nil {
			t.Errorf("%s: cache.dir %q overlaps origin root %q, want refusal", name, dir, root)
		}
	}

	cfg := config.Default()
	cfg.Origins.Local.Root = root
	cfg.Cache.Dir = filepath.Join(t.TempDir(), "cache")
	if err := Validate(cfg); err != nil {
		t.Errorf("separate cache.dir refused: %v", err)
	}
}
