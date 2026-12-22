package origin

import (
	"context"
	"errors"
	"io"
)

// Reserver accounts for source bytes as they arrive, so a shared memory budget
// is enforced while a body is read, not after. A nil Reserver disables accounting.
type Reserver interface {
	Grow(ctx context.Context, n int64) error
}

// readChunk is the read granularity; each chunk is reserved before it is kept.
const readChunk = 32 << 10

// readBounded reads r up to limit bytes, reserving each chunk first.
func readBounded(ctx context.Context, r io.Reader, limit int64, res Reserver) ([]byte, error) {
	var out []byte
	buf := make([]byte, readChunk)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			if int64(len(out))+int64(n) > limit {
				return nil, ErrTooLarge
			}
			if res != nil {
				if gerr := res.Grow(ctx, int64(n)); gerr != nil {
					return nil, gerr
				}
			}
			out = append(out, buf[:n]...)
		}
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
	}
}
