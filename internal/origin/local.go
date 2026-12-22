// Package origin fetches source bytes. Each origin sits behind the same
// narrow contract so the HTTP and processing layers never see paths or URLs.
package origin

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var (
	// ErrInvalidPath reports a malformed source path or upstream URL.
	ErrInvalidPath = errors.New("invalid source path")
	// ErrNotFound reports a source path that does not exist under the origin root.
	ErrNotFound = errors.New("source not found")
	// ErrPathEscape reports a source path that resolves outside the origin root.
	ErrPathEscape = errors.New("source escapes origin root")
	// ErrNotRegular reports a source path that is not a regular file.
	ErrNotRegular = errors.New("source is not a regular file")
	// ErrTooLarge reports a source over the input size limit.
	ErrTooLarge = errors.New("source exceeds size limit")
)

// Local serves files from one directory tree. Opens go through an os.Root, so
// the kernel refuses any path that resolves outside it, including a symlink
// swapped in after a check. A separate EvalSymlinks-then-open step would leave
// a window between the two.
type Local struct {
	root     string // canonical, absolute, with no trailing separator
	dir      *os.Root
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
	dir, err := os.OpenRoot(canon)
	if err != nil {
		return nil, fmt.Errorf("local origin root: %w", err)
	}
	return &Local{root: canon, dir: dir, maxBytes: maxBytes}, nil
}

// Close releases the root handle.
func (l *Local) Close() error { return l.dir.Close() }

// Fetch returns the bytes of the file at rel, relative to the root.
// Errors never include the host path of the root.
func (l *Local) Fetch(ctx context.Context, rel string, res Reserver) ([]byte, error) {
	if err := ValidatePath(rel); err != nil {
		return nil, err
	}
	f, err := l.dir.Open(filepath.FromSlash(rel))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrNotFound
		}
		if errors.Is(err, fs.ErrPermission) || strings.Contains(err.Error(), "escapes from parent") {
			return nil, ErrPathEscape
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
	return readBounded(ctx, f, l.maxBytes, res)
}

// PathError is an invalid source path. Reason is the client-facing text, the
// same wording murklet returns, so the 400 body matches.
type PathError struct{ Reason string }

// Error implements error.
func (e *PathError) Error() string { return ErrInvalidPath.Error() + ": " + e.Reason }

// Is makes a PathError match ErrInvalidPath.
func (e *PathError) Is(target error) bool { return target == ErrInvalidPath }

// ValidatePath rejects unsafe paths before touching the filesystem. The checks
// and their order follow murklet's resolve_candidate.
func ValidatePath(rel string) error {
	switch {
	case rel == "":
		return &PathError{"path must not be empty"}
	case strings.ContainsRune(rel, 0):
		return &PathError{"path must not contain null bytes"}
	case strings.ContainsRune(rel, '\\'):
		return &PathError{"path must not contain backslashes"}
	case strings.HasPrefix(rel, "/"):
		return &PathError{"path must be relative, not absolute"}
	}
	for seg := range strings.SplitSeq(rel, "/") {
		switch seg {
		case "":
			return &PathError{"path must not contain empty or trailing slash segments"}
		case ".":
			return &PathError{"current-directory segments ('.') are not permitted"}
		case "..":
			return &PathError{"path traversal ('..') is not permitted"}
		}
	}
	return nil
}
