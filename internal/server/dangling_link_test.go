package server

import (
	"os"
	"path/filepath"
	"testing"
)

// A cache.dir that is a dangling symlink into the origin root must be refused: creating
// the cache would make MkdirAll create the link's target, inside the origin, and cleanup
// later deletes two-hex-digit directories there.
func TestDanglingSymlinkIntoOriginIsRefused(t *testing.T) {
	outside := t.TempDir()
	origin := filepath.Join(outside, "origin")
	if err := os.MkdirAll(filepath.Join(origin, "photos"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(outside, "cache")
	if err := os.Symlink(filepath.Join(origin, "photos", "missing", "cache"), link); err != nil {
		t.Fatal(err)
	}
	if err := checkCacheDirOverlap(link, origin); err == nil {
		t.Fatal("dangling link into origin was accepted")
	}
}

// A symlink loop must be refused, not hang the check.
func TestSymlinkLoopInCacheDirIsRefused(t *testing.T) {
	outside := t.TempDir()
	origin := filepath.Join(outside, "origin")
	if err := os.MkdirAll(origin, 0o755); err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(outside, "a")
	b := filepath.Join(outside, "b")
	if err := os.Symlink(b, a); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(a, b); err != nil {
		t.Fatal(err)
	}
	if err := checkCacheDirOverlap(a, origin); err == nil {
		t.Fatal("symlink loop was accepted")
	}
}

// A dangling link that points outside the origin is a valid cache directory.
func TestDanglingSymlinkOutsideOriginIsAccepted(t *testing.T) {
	outside := t.TempDir()
	origin := filepath.Join(outside, "origin")
	if err := os.MkdirAll(origin, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(outside, "cache")
	if err := os.Symlink(filepath.Join(outside, "elsewhere", "cache"), link); err != nil {
		t.Fatal(err)
	}
	if err := checkCacheDirOverlap(link, origin); err != nil {
		t.Fatalf("benign dangling link refused: %v", err)
	}
}
