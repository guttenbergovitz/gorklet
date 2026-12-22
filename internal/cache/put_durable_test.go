package cache

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A successful Put leaves only the final entry: no temp file under the shard,
// and Get returns the exact bytes written.
func TestPutLeavesNoTempFileAndRoundTrips(t *testing.T) {
	root := t.TempDir()
	c, err := NewFS(root, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	k := key(t, "a.png", 10)
	want := []byte("payload-bytes")
	if err := c.Put(k, want); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(filepath.Join(root, k.SourceDigest[:2], k.SourceDigest, k.FileName()))
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".tmp-") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
	got, ok, err := c.Get(k)
	if err != nil || !ok {
		t.Fatalf("Get after Put: ok=%v err=%v", ok, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("Get = %q, want %q", got, want)
	}
}
