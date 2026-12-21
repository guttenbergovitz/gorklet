package cache

import (
	"sync"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// Epochs linearises purges with cache writes. A cache miss takes a Token before
// it fetches; Store writes only if no purge covering that source has run since.
// Without this a request started before a purge could write the stale result
// back after it.
type Epochs struct {
	fs *FS

	mu     sync.RWMutex // writes share it; purges take it exclusively
	global uint64
	perSrc map[string]uint64
}

// Token records the invalidation state of one source at the start of a miss.
type Token struct {
	digest string
	global uint64
	src    uint64
}

// NewEpochs wraps fs with invalidation epochs.
func NewEpochs(fs *FS) *Epochs {
	return &Epochs{fs: fs, perSrc: map[string]uint64{}}
}

// Token captures the current epoch of sourceDigest.
func (e *Epochs) Token(sourceDigest string) Token {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return Token{digest: sourceDigest, global: e.global, src: e.perSrc[sourceDigest]}
}

// Store writes data unless a purge covering the token ran after it. It reports
// whether the entry was written. A skipped write is not an error: the response
// is still served, it just is not cached.
func (e *Epochs) Store(t Token, k spec.CacheKey, data []byte) (bool, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.global != t.global || e.perSrc[t.digest] != t.src {
		return false, nil
	}
	return true, e.fs.Put(k, data)
}

// Purge removes all variants of one source. It returns the number removed.
func (e *Epochs) Purge(sourceDigest string) (int64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.perSrc[sourceDigest]++
	return e.fs.PurgeSource(sourceDigest)
}

// CleanupAll removes every variant. It returns the number of files removed.
func (e *Epochs) CleanupAll() (int64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.global++
	return e.fs.Cleanup()
}
