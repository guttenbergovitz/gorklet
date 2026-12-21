// Package watermark loads the named watermark images declared in config.
// They are read and decoded once at startup; requests never touch the disk
// for a watermark and cannot name a path.
package watermark

import (
	"fmt"
	"image"
	"io"
	"os"

	"github.com/guttenbergovitz/gorklet/internal/transform"
)

// Registry holds decoded watermarks keyed by logical name.
type Registry struct {
	images map[string]*image.NRGBA
}

// Load reads and decodes every watermark. Files are bounded by maxBytes and
// decoded images by lim, as for source images.
func Load(paths map[string]string, maxBytes int64, lim transform.Limits) (*Registry, error) {
	r := &Registry{images: make(map[string]*image.NRGBA, len(paths))}
	for name, path := range paths {
		img, err := loadOne(path, maxBytes, lim)
		if err != nil {
			return nil, fmt.Errorf("watermark %q: %w", name, err)
		}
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

func loadOne(path string, maxBytes int64, lim transform.Limits) (*image.NRGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > maxBytes {
		return nil, fmt.Errorf("%s exceeds max_input_bytes", path)
	}
	return transform.Decode(raw, lim)
}
