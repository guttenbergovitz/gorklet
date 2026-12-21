// Package origin fetches source bytes. Each origin sits behind the same
// narrow contract so the HTTP and processing layers never see paths or URLs.
package origin

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrInvalidPath = errors.New("invalid source path")
	ErrNotFound    = errors.New("source not found")
	ErrPathEscape  = errors.New("source escapes origin root")
	ErrNotRegular  = errors.New("source is not a regular file")
	ErrTooLarge    = errors.New("source exceeds size limit")
)

// Local serves files from one directory tree.
type Local struct {
	root     string // canonical, absolute, with no trailing separator
	maxBytes int64
}

// NewLocal canonicalises root and checks it is a directory.
func NewLocal(root string, maxBytes int64) (*Local, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	canon, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("local origin root: %w", err)
	}
	fi, err := os.Stat(canon)
	if err != nil {
		return nil, fmt.Errorf("local origin root: %w", err)
	}
	if !fi.IsDir() {
		return nil, errors.New("local origin root is not a directory")
	}
	return &Local{root: canon, maxBytes: maxBytes}, nil
}

// Fetch returns the bytes of the file at rel, relative to the root.
// Errors never include the host path of the root.
func (l *Local) Fetch(rel string) ([]byte, error) {
	if err := ValidatePath(rel); err != nil {
		return nil, err
	}
	joined := filepath.Join(l.root, filepath.FromSlash(rel))
	resolved, err := filepath.EvalSymlinks(joined)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if !strings.HasPrefix(resolved, l.root+string(filepath.Separator)) {
		return nil, ErrPathEscape
	}
	f, err := os.Open(resolved)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	defer func() { _ = f.Close() }()

	fi, err := f.Stat() // checked on the open handle, not the path
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, ErrNotRegular
	}
	if fi.Size() > l.maxBytes {
		return nil, ErrTooLarge
	}
	// Bounded read: the file may grow after Stat.
	data, err := io.ReadAll(io.LimitReader(f, l.maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > l.maxBytes {
		return nil, ErrTooLarge
	}
	return data, nil
}

// ValidatePath rejects paths that are unsafe before touching the filesystem.
func ValidatePath(rel string) error {
	if rel == "" || strings.ContainsRune(rel, 0) || strings.ContainsRune(rel, '\\') || strings.HasPrefix(rel, "/") {
		return ErrInvalidPath
	}
	for seg := range strings.SplitSeq(rel, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return ErrInvalidPath
		}
	}
	return nil
}
