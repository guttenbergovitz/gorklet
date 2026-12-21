package origin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalRefusesSymlinkEscape(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside")
	for _, d := range []string{root, outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	secret := filepath.Join(outside, "secret.png")
	if err := os.WriteFile(secret, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(root, "link.png")); err != nil {
		t.Fatal(err)
	}
	l, err := NewLocal(root, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()

	_, err = l.Fetch(context.Background(), "link.png", nil)
	if !errors.Is(err, ErrPathEscape) {
		t.Fatalf("symlink to outside root: got %v, want ErrPathEscape", err)
	}
	_, err = l.Fetch(context.Background(), "missing.png", nil)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing file: got %v, want ErrNotFound", err)
	}
}
