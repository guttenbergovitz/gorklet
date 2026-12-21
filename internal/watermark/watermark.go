// Package watermark loads the named watermark images declared in config.
// They are read and decoded once at startup; requests never touch the disk
// for a watermark and cannot name a path.
package watermark

import (
	"encoding/hex"
	"fmt"
	"image"
	"io"
	"os"

	"github.com/zeebo/blake3"

	"github.com/guttenbergovitz/gorklet/internal/transform"
)

// Registry holds decoded watermarks keyed by logical name.
type Registry struct {
	images  map[string]*image.NRGBA
	digests map[string]string // BLAKE3 hex of each file's bytes
}

// Digests returns the BLAKE3 hex digest of each watermark file, by name. The
// cache compares them at startup to drop variants made from a replaced file.
func (r *Registry) Digests() map[string]string {
	out := make(map[string]string, len(r.digests))
	for k, v := range r.digests {
		out[k] = v
	}
	return out
}

// Load reads and decodes every watermark. Files are bounded by maxBytes and
// decoded images by lim, as for source images.
func Load(paths map[string]string, maxBytes int64, lim transform.Limits) (*Registry, error) {
	r := &Registry{
		images:  make(map[string]*image.NRGBA, len(paths)),
		digests: make(map[string]string, len(paths)),
	}
	for name, path := range paths {
		img, digest, err := loadOne(path, maxBytes, lim)
		if err != nil {
			return nil, fmt.Errorf("watermark %q: %w", name, err)
		}
		r.digests[name] = digest
		r.images[name] = img
	}
	return r, nil
}

// Get returns the decoded watermark for name.
func (r *Registry) Get(name string) (*image.NRGBA, bool) {
	if r == nil {
		return nil, false
	}
	img, ok := r.images[name]
	return img, ok
}

func loadOne(path string, maxBytes int64, lim transform.Limits) (*image.NRGBA, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, "", err
	}
	if !st.Mode().IsRegular() {
		return nil, "", fmt.Errorf("%s is not a regular file", path)
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(raw)) > maxBytes {
		return nil, "", fmt.Errorf("%s exceeds max_input_bytes", path)
	}
	sum := blake3.Sum256(raw)
	img, err := transform.Decode(raw, lim)
	if err != nil {
		return nil, "", err
	}
	return img, hex.EncodeToString(sum[:]), nil
}
