package cache

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

func key(t *testing.T, src string, w int) spec.CacheKey {
	t.Helper()
	sp := spec.Spec{Format: spec.PNG, W: w}
	return spec.Key("local", src, sp)
}

func TestLayoutIsShardSourceDigest(t *testing.T) {
	root := t.TempDir()
	c, err := NewFS(root, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	k := key(t, "a.png", 10)
	if err = c.Put(k, []byte("x")); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, k.SourceDigest[:2], k.SourceDigest, k.FileName())
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("entry not at %s: %v", want, err)
	}
}

func TestPurgeSourceLeavesOtherSourcesAndTempFiles(t *testing.T) {
	root := t.TempDir()
	c, err := NewFS(root, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	a1, a2, b := key(t, "a.png", 10), key(t, "a.png", 20), key(t, "b.png", 10)
	for _, k := range []spec.CacheKey{a1, a2, b} {
		if err = c.Put(k, []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	tmp := filepath.Join(root, a1.SourceDigest[:2], a1.SourceDigest, ".tmp-inflight")
	if err = os.WriteFile(tmp, []byte("partial"), 0o644); err != nil {
		t.Fatal(err)
	}

	n, err := c.PurgeSource(a1.SourceDigest)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("removed %d, want 2", n)
	}
	if _, _, err := c.Get(b); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tmp); err != nil {
		t.Fatal("hidden temp file must survive purge")
	}
	if n, err := c.PurgeSource(a1.SourceDigest); err != nil || n != 0 {
		t.Fatalf("second purge: %d %v", n, err)
	}
}

func TestEpochsRefuseStaleWrite(t *testing.T) {
	c, err := NewFS(t.TempDir(), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	e := NewEpochs(c)
	k := key(t, "a.png", 10)

	tok := e.Token(k.SourceDigest)
	if _, err = e.Purge(k.SourceDigest); err != nil {
		t.Fatal(err)
	}
	stored, err := e.Store(tok, k, []byte("stale"))
	if err != nil || stored {
		t.Fatalf("write started before purge must be refused: stored=%v err=%v", stored, err)
	}
	if _, ok, _ := c.Get(k); ok {
		t.Fatal("stale result reached disk")
	}

	fresh := e.Token(k.SourceDigest)
	if stored, err := e.Store(fresh, k, []byte("ok")); err != nil || !stored {
		t.Fatalf("fresh write: stored=%v err=%v", stored, err)
	}

	global := e.Token(k.SourceDigest)
	if _, err := e.CleanupAll(); err != nil {
		t.Fatal(err)
	}
	if stored, _ := e.Store(global, k, []byte("x")); stored {
		t.Fatal("write started before cleanup must be refused")
	}
}
