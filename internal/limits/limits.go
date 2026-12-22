// Package limits holds the concurrency and memory gates that protect the
// service under load. A saturated gate sheds the request with a Busy error,
// which the server turns into 503 Retry-After, as murklet does.
package limits

import (
	"context"
	"errors"
	"fmt"
	"time"

	"golang.org/x/sync/semaphore"
)

// Reason names the gate that rejected a request.
type Reason string

const (
	// Pending means the request was rejected at once: too many cache misses were already in flight.
	Pending Reason = "pending" // too many cache-miss requests in flight; rejected without waiting
	// Fetch means the request was rejected because no origin fetch slot opened within the queue timeout.
	Fetch Reason = "fetch" // no origin fetch slot within the queue timeout
	// Transform means the request was rejected because no CPU slot opened within the queue timeout.
	Transform Reason = "transform" // no CPU slot within the queue timeout
	// Budget means the raw source byte budget stayed exhausted for the whole queue timeout.
	Budget Reason = "budget" // raw source byte budget exhausted within the queue timeout
)

// Busy reports a saturated gate. The server answers 503 with Retry-After.
type Busy struct{ Reason Reason }

// ErrDecodedTooLarge means one request's decoded charge exceeds the whole decoded
// budget, so waiting cannot help. The server answers 413, not 503.
var ErrDecodedTooLarge = errors.New("decoded size exceeds the decoded memory budget")

// Error implements error.
func (b Busy) Error() string { return fmt.Sprintf("server busy: %s limit reached", b.Reason) }

// Gates are shared by all requests. Build one with New.
type Gates struct {
	pending    *semaphore.Weighted
	fetch      *semaphore.Weighted
	transform  *semaphore.Weighted
	budget     *semaphore.Weighted
	budgetMax  int64
	decoded    *semaphore.Weighted
	decodedMax int64
	timeout    time.Duration
}

// New builds the gates. timeout bounds how long a request waits for a fetch
// slot, a transform slot or budget bytes.
func New(maxPending, maxFetch, maxTransform int, maxBytes, maxDecodedBytes int64, timeout time.Duration) *Gates {
	return &Gates{
		pending:    semaphore.NewWeighted(int64(maxPending)),
		fetch:      semaphore.NewWeighted(int64(maxFetch)),
		transform:  semaphore.NewWeighted(int64(maxTransform)),
		budget:     semaphore.NewWeighted(maxBytes),
		budgetMax:  maxBytes,
		decoded:    semaphore.NewWeighted(maxDecodedBytes),
		decodedMax: maxDecodedBytes,
		timeout:    timeout,
	}
}

// TryPending takes a pending slot without waiting. The returned func releases it.
func (g *Gates) TryPending() (func(), error) {
	if !g.pending.TryAcquire(1) {
		return nil, Busy{Reason: Pending}
	}
	return func() { g.pending.Release(1) }, nil
}

// AcquireFetch waits up to the queue timeout for a fetch slot.
func (g *Gates) AcquireFetch(ctx context.Context) (func(), error) {
	return g.acquire(ctx, g.fetch, Fetch)
}

// AcquireTransform waits up to the queue timeout for a CPU slot.
func (g *Gates) AcquireTransform(ctx context.Context) (func(), error) {
	return g.acquire(ctx, g.transform, Transform)
}

func (g *Gates) acquire(ctx context.Context, s *semaphore.Weighted, r Reason) (func(), error) {
	ctx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()
	if err := s.Acquire(ctx, 1); err != nil {
		return nil, Busy{Reason: r}
	}
	return func() { s.Release(1) }, nil
}

// Reservation tracks the raw source bytes one request holds. Grow is called
// before each chunk is kept, so memory is counted as it arrives, not after.
type Reservation struct {
	g           *Gates
	held        int64
	heldDecoded int64
}

// Reserve starts an empty reservation.
func (g *Gates) Reserve() *Reservation { return &Reservation{g: g} }

// Grow reserves n more bytes, waiting up to the queue timeout. It returns Busy
// (reason Budget) when the budget stays full or n alone exceeds the whole budget.
func (r *Reservation) Grow(ctx context.Context, n int64) error {
	if n <= 0 {
		return nil
	}
	if n > r.g.budgetMax {
		return Busy{Reason: Budget}
	}
	ctx, cancel := context.WithTimeout(ctx, r.g.timeout)
	defer cancel()
	if err := r.g.budget.Acquire(ctx, n); err != nil {
		return Busy{Reason: Budget}
	}
	r.held += n
	return nil
}

// GrowDecoded reserves n bytes of decoded pixel memory from the decoded budget,
// separate from the source budget so a large decode cannot starve raw uploads.
// It returns Busy (reason Budget) when the budget stays full or n exceeds it.
func (r *Reservation) GrowDecoded(ctx context.Context, n int64) error {
	if n <= 0 {
		return nil
	}
	if n > r.g.decodedMax {
		return ErrDecodedTooLarge
	}
	ctx, cancel := context.WithTimeout(ctx, r.g.timeout)
	defer cancel()
	if err := r.g.decoded.Acquire(ctx, n); err != nil {
		return Busy{Reason: Budget}
	}
	r.heldDecoded += n
	return nil
}

// Release returns every byte this reservation holds. Call it when the request ends.
func (r *Reservation) Release() {
	if r.held > 0 {
		r.g.budget.Release(r.held)
		r.held = 0
	}
	if r.heldDecoded > 0 {
		r.g.decoded.Release(r.heldDecoded)
		r.heldDecoded = 0
	}
}
