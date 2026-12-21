package cache

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

func TestEnsureRenderVersion(t *testing.T) {
	root := t.TempDir()
	c, err := NewFS(root, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	k := spec.Key("local", "a.jpg", spec.Spec{W: 10})
	put := func() {
		t.Helper()
		if e := c.Put(k, []byte("variant")); e != nil {
			t.Fatal(e)
		}
	}
	present := func() bool {
		t.Helper()
		_, ok, e := c.Get(k)
		if e != nil {
			t.Fatal(e)
		}
		return ok
	}

	// First start on an empty root: nothing to clear, marker written.
	n, e := c.EnsureRenderVersion("1")
	if e != nil || n != 0 {
		t.Fatalf("first start: removed %d, err %v", n, e)
	}
	put()
	// Same version: entries survive a restart.
	n, e = c.EnsureRenderVersion("1")
	if e != nil || n != 0 {
		t.Fatalf("same version: removed %d, err %v", n, e)
	}
	if !present() {
		t.Fatal("entry lost on same version")
	}
	// New version: stale entries go, marker is updated.
	if _, e = c.EnsureRenderVersion("2"); e != nil {
		t.Fatal(e)
	}
	if present() {
		t.Fatal("stale entry survived a version bump")
	}
	b, err := os.ReadFile(filepath.Join(root, renderMarker))
	if err != nil || string(b) != "2\n" {
		t.Fatalf("marker: %q, %v", b, err)
	}
}

func TestEnsureRenderVersionClearsUnversionedRoot(t *testing.T) {
	root := t.TempDir()
	c, err := NewFS(root, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	k := spec.Key("local", "a.jpg", spec.Spec{W: 10})
	if err := c.Put(k, []byte("old")); err != nil {
		t.Fatal(err)
	}
	n, e := c.EnsureRenderVersion("1")
	if e != nil || n == 0 {
		t.Fatalf("unversioned root must be cleared: removed %d, err %v", n, e)
	}
	if _, ok, _ := c.Get(k); ok {
		t.Fatal("unversioned entry survived")
	}
}
