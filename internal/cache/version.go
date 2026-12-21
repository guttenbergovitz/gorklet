package cache

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RenderVersion identifies how this build renders a canonical transform. Bump
// it whenever the bytes or pixels produced for an unchanged cache key change
// (resampling, alpha, EXIF rules, encoder settings). Keys stay identical to
// murklet's, so this marker is the only signal that old variants are stale.
const RenderVersion = "2"

const renderMarker = ".gorklet-render"

// EnsureRenderVersion makes sure the cache holds variants rendered by version v.
// If the root has no marker, or a marker with another version, every entry is
// removed and the marker is rewritten. It reports how many files were removed.
//
// A cache root must not be shared with murklet: a missing marker is treated as
// foreign or unversioned content and cleared.
func (c *FS) EnsureRenderVersion(v string) (int64, error) {
	cur, err := os.ReadFile(filepath.Join(c.root, renderMarker))
	if err == nil && strings.TrimSpace(string(cur)) == v {
		return 0, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, fmt.Errorf("render marker: %w", err)
	}
	removed, err := c.Cleanup()
	if err != nil {
		return removed, fmt.Errorf("clearing stale cache: %w", err)
	}
	tmp := filepath.Join(c.root, renderMarker+".tmp")
	if err := os.WriteFile(tmp, []byte(v+"\n"), 0o644); err != nil {
		return removed, fmt.Errorf("render marker: %w", err)
	}
	if err := os.Rename(tmp, filepath.Join(c.root, renderMarker)); err != nil {
		return removed, fmt.Errorf("render marker: %w", err)
	}
	return removed, nil
}
