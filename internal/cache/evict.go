package cache

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// EvictionReport counts what one sweep did.
type EvictionReport struct {
	ExpiredRemoved   int64
	EvictedForSize   int64
	FreedBytes       int64
	RemainingEntries int64
	RemainingBytes   int64
}

type diskEntry struct {
	path string
	size int64
	mod  time.Time
}

// Evict removes entries older than the TTL, then the oldest entries while the
// cache is over its byte budget. Hidden temporary files are skipped, so a
// concurrent write is never disturbed. Empty source and shard directories are
// pruned afterwards.
func (c *FS) Evict(now time.Time) (EvictionReport, error) {
	var rep EvictionReport
	entries, err := collectEntries(c.root)
	if err != nil {
		return rep, err
	}

	if c.ttl > 0 {
		kept := entries[:0]
		for _, e := range entries {
			if now.Sub(e.mod) < c.ttl {
				kept = append(kept, e)
				continue
			}
			if removed, err := removeFile(e.path); err != nil {
				return rep, err
			} else if removed {
				rep.ExpiredRemoved++
				rep.FreedBytes += e.size
			}
		}
		entries = kept
	}

	var total int64
	for _, e := range entries {
		total += e.size
	}
	remaining := int64(len(entries))
	if c.maxTotal > 0 && total > c.maxTotal {
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].mod.Equal(entries[j].mod) {
				return entries[i].path < entries[j].path
			}
			return entries[i].mod.Before(entries[j].mod)
		})
		for _, e := range entries {
			if total <= c.maxTotal {
				break
			}
			if removed, err := removeFile(e.path); err != nil {
				return rep, err
			} else if removed {
				rep.EvictedForSize++
				rep.FreedBytes += e.size
				total -= e.size
				remaining--
			}
		}
	}

	pruneEmptyDirs(c.root)
	rep.RemainingEntries = remaining
	rep.RemainingBytes = total
	return rep, nil
}

// removeFile reports whether it removed the file. A file already gone is not an error.
func removeFile(path string) (bool, error) {
	err := os.Remove(path)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

func collectEntries(dir string) ([]diskEntry, error) {
	var out []diskEntry
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(d.Name(), ".") && path != dir {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if errors.Is(err, os.ErrNotExist) {
			return nil // removed between listing and stat, by a purge or another sweep
		}
		if err != nil {
			return err
		}
		out = append(out, diskEntry{path: path, size: info.Size(), mod: info.ModTime()})
		return nil
	})
	return out, err
}

// pruneEmptyDirs removes empty source directories, then empty shard directories.
// os.Remove only succeeds on empty directories, so non-empty ones are left alone.
func pruneEmptyDirs(root string) {
	shards, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, shard := range shards {
		if !shard.IsDir() {
			continue
		}
		shardPath := filepath.Join(root, shard.Name())
		sources, err := os.ReadDir(shardPath)
		if err != nil {
			continue
		}
		for _, src := range sources {
			if src.IsDir() {
				_ = os.Remove(filepath.Join(shardPath, src.Name()))
			}
		}
		_ = os.Remove(shardPath)
	}
}

// orphanTempAge is how old a .tmp-* file must be before RemoveOrphanTemps deletes it.
const orphanTempAge = time.Hour

// RemoveOrphanTemps deletes .tmp-* files that a crash between CreateTemp and rename left
// behind. Call it at startup, before any write is in flight: Evict must not touch them,
// because a live write is one of them. collectEntries skips dot-prefixed names, so the
// TTL and size sweeps never reclaim them otherwise.
func (c *FS) RemoveOrphanTemps(now time.Time) error {
	root := c.root
	return filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.IsDir() || !strings.HasPrefix(d.Name(), ".tmp-") {
			return nil
		}
		info, err := d.Info()
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if now.Sub(info.ModTime()) >= orphanTempAge {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		return nil
	})
}
