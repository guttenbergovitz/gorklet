// Package cache is the filesystem variant cache. Entries are immutable:
// writes go to a temporary file and are renamed into place, so readers never
// see a partial file.
package cache

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// ErrTooLarge is returned by Put when an entry exceeds the configured limit.
var ErrTooLarge = errors.New("cache entry exceeds size limit")

// FS stores variants under root/<shard>/<source digest>/<digest>.<ext>, the same
// layout murklet uses. The source directory is what makes a per-source purge a
// single directory removal.
type FS struct {
	root     string
	maxEntry int64
	ttl      time.Duration // zero disables expiry
	maxTotal int64         // zero disables the byte budget
}

// WithRetention sets the entry lifetime enforced on reads and the disk budget
// enforced by Evict. Zero disables either.
func (c *FS) WithRetention(ttl time.Duration, maxTotal int64) *FS {
	c.ttl = ttl
	c.maxTotal = maxTotal
	return c
}

// NewFS creates root if needed and canonicalises it.
func NewFS(root string, maxEntry int64) (*FS, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("cache root: %w", err)
	}
	canon, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("cache root: %w", err)
	}
	return &FS{root: canon, maxEntry: maxEntry}, nil
}

func (c *FS) path(k spec.CacheKey) (dir, file string) {
	dir = filepath.Join(c.root, k.ShardDir(), k.SourceDigest)
	return dir, filepath.Join(dir, k.FileName())
}

// PurgeSource removes every variant stored for sourceDigest and prunes the empty
// source and shard directories. Hidden temporary files are left alone. It returns
// the number of variants removed.
func (c *FS) PurgeSource(sourceDigest string) (int64, error) {
	if len(sourceDigest) != 64 {
		return 0, fmt.Errorf("purge: malformed source digest")
	}
	shardDir := filepath.Join(c.root, sourceDigest[:2])
	sourceDir := filepath.Join(shardDir, sourceDigest)

	entries, err := os.ReadDir(sourceDir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var n int64
	for _, e := range entries {
		if e.Name()[0] == '.' {
			continue
		}
		if err := os.Remove(filepath.Join(sourceDir, e.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
			return n, err
		}
		n++
	}
	// Best effort: a directory still holding a temp file stays until it is renamed.
	_ = os.Remove(sourceDir)
	_ = os.Remove(shardDir)
	return n, nil
}

// Get returns the cached bytes, or ok=false on a miss.
func (c *FS) Get(k spec.CacheKey) ([]byte, bool, error) {
	_, file := c.path(k)
	f, err := os.Open(file)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = f.Close() }()
	if c.ttl > 0 {
		st, serr := f.Stat()
		if serr != nil {
			return nil, false, serr
		}
		if time.Since(st.ModTime()) >= c.ttl {
			// Expired: remove it so the next request writes a fresh variant.
			_ = f.Close()
			_ = os.Remove(file)
			return nil, false, nil
		}
	}
	data, err := io.ReadAll(io.LimitReader(f, c.maxEntry+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(data)) > c.maxEntry {
		return nil, false, ErrTooLarge
	}
	return data, true, nil
}

// Put writes an entry atomically.
func (c *FS) Put(k spec.CacheKey, data []byte) error {
	if int64(len(data)) > c.maxEntry {
		return ErrTooLarge
	}
	dir, file := c.path(k)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	// Flush the bytes before the rename, and the rename before returning, so a
	// crash cannot leave a short file under the final name (served as a HIT).
	_, werr := tmp.Write(data)
	if werr == nil {
		werr = tmp.Sync()
	}
	cerr := tmp.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Rename(tmpName, file)
	}
	if werr == nil {
		werr = syncDir(dir)
	}
	if werr != nil {
		_ = os.Remove(tmpName)
		return werr
	}
	return nil
}

// syncDir makes a rename in dir durable.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	serr := d.Sync()
	cerr := d.Close()
	if serr != nil {
		return serr
	}
	return cerr
}

// Cleanup removes gorklet's shard directories and their entries. It returns the
// number of files removed. Anything else in root (the render marker, or files
// that are not the cache's) is left alone, so pointing the cache at a shared
// directory cannot delete the other contents.
func (c *FS) Cleanup() (int64, error) {
	var n int64
	entries, err := os.ReadDir(c.root)
	if err != nil {
		return 0, err
	}
	for _, e := range entries {
		if !e.IsDir() || !isShardName(e.Name()) {
			continue
		}
		p := filepath.Join(c.root, e.Name())
		err := filepath.WalkDir(p, func(_ string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				n++
			}
			return err
		})
		if err != nil {
			return n, err
		}
		if err := os.RemoveAll(p); err != nil {
			return n, err
		}
	}
	return n, nil
}

// isShardName reports whether name is a shard directory: two lowercase hex
// digits, the first two characters of a source digest.
func isShardName(name string) bool {
	if len(name) != 2 {
		return false
	}
	for i := 0; i < 2; i++ {
		c := name[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
