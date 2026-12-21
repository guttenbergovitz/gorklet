package cache

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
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

const watermarkMarker = ".gorklet-watermarks"

// EnsureWatermarks compares the digest of each watermark file with the one stored
// at the last start. Variants do not record which watermark they used, so any
// change (a replaced, added or removed file) clears the whole cache. The new
// digests are then stored. It reports how many files were removed.
func (c *FS) EnsureWatermarks(digests map[string]string) (int64, error) {
	want := encodeDigests(digests)
	cur, err := os.ReadFile(filepath.Join(c.root, watermarkMarker))
	if err == nil && string(cur) == want {
		return 0, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, fmt.Errorf("watermark marker: %w", err)
	}
	removed, err := c.Cleanup()
	if err != nil {
		return removed, fmt.Errorf("clearing cache for changed watermarks: %w", err)
	}
	tmp := filepath.Join(c.root, watermarkMarker+".tmp")
	if err := os.WriteFile(tmp, []byte(want), 0o644); err != nil {
		return removed, fmt.Errorf("watermark marker: %w", err)
	}
	if err := os.Rename(tmp, filepath.Join(c.root, watermarkMarker)); err != nil {
		return removed, fmt.Errorf("watermark marker: %w", err)
	}
	return removed, nil
}

// encodeDigests writes "name digest" lines in name order, so equal maps give equal bytes.
func encodeDigests(d map[string]string) string {
	names := make([]string, 0, len(d))
	for n := range d {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, n := range names {
		fmt.Fprintf(&b, "%s %s\n", n, d[n])
	}
	return b.String()
}
