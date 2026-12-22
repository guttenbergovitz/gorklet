package limits

import (
	"context"
	"errors"
	"testing"
	"time"
)

func busyReason(err error) Reason {
	if b, ok := errors.AsType[Busy](err); ok {
		return b.Reason
	}
	return ""
}

func TestPendingRejectsWithoutWaiting(t *testing.T) {
	g := New(2, 4, 4, 1<<20, 1<<30, time.Second)
	r1, err1 := g.TryPending()
	r2, err2 := g.TryPending()
	if err1 != nil || err2 != nil {
		t.Fatalf("first two must pass: %v %v", err1, err2)
	}
	start := time.Now()
	if _, err := g.TryPending(); busyReason(err) != Pending {
		t.Fatalf("third: got %v, want busy(pending)", err)
	}
	if time.Since(start) > 100*time.Millisecond {
		t.Fatal("pending gate must not wait")
	}
	r1()
	if _, err := g.TryPending(); err != nil {
		t.Fatalf("after release: %v", err)
	}
	r2()
}

func TestQueueTimeoutSheds(t *testing.T) {
	g := New(10, 1, 1, 1<<20, 1<<30, 50*time.Millisecond)
	release, err := g.AcquireFetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := g.AcquireFetch(context.Background()); busyReason(err) != Fetch {
		t.Fatalf("got %v, want busy(fetch) after timeout", err)
	}
	if _, err := g.AcquireTransform(context.Background()); err != nil {
		t.Fatalf("transform gate is independent: %v", err)
	}
}

func TestBudgetReservationGrowsReleasesAndSheds(t *testing.T) {
	g := New(10, 10, 10, 100, 1<<30, 50*time.Millisecond)
	ctx := context.Background()

	a := g.Reserve()
	if err := a.Grow(ctx, 60); err != nil {
		t.Fatal(err)
	}
	b := g.Reserve()
	if err := b.Grow(ctx, 60); busyReason(err) != Budget {
		t.Fatalf("60 over 40 free: got %v, want busy(budget)", err)
	}
	if err := b.Grow(ctx, 101); busyReason(err) != Budget {
		t.Fatalf("single chunk larger than the budget: got %v", err)
	}
	a.Release()
	if err := b.Grow(ctx, 60); err != nil {
		t.Fatalf("after release: %v", err)
	}
	b.Release()
	b.Release() // idempotent
	c := g.Reserve()
	if err := c.Grow(ctx, 100); err != nil {
		t.Fatalf("budget must be fully back after release: %v", err)
	}
	c.Release()
}

// Decoded bytes have their own budget: a full decoded budget refuses GrowDecoded
// while source bytes remain available, and Release returns both.
func TestDecodedBudgetIsSeparateAndReleased(t *testing.T) {
	g := New(10, 10, 10, 1<<20, 100, 50*time.Millisecond)
	r := g.Reserve()
	if err := r.GrowDecoded(context.Background(), 100); err != nil {
		t.Fatalf("first decoded grow: %v", err)
	}
	other := g.Reserve()
	if err := other.GrowDecoded(context.Background(), 1); err == nil {
		t.Fatal("decoded budget should be full")
	}
	if err := other.Grow(context.Background(), 1024); err != nil {
		t.Fatalf("source budget must be unaffected: %v", err)
	}
	r.Release()
	other.Release()
	if err := other.GrowDecoded(context.Background(), 100); err != nil {
		t.Fatalf("decoded budget not returned on Release: %v", err)
	}
}

// A single decoded request larger than the whole budget is refused at once.
func TestDecodedRequestLargerThanBudgetIsRefused(t *testing.T) {
	g := New(10, 10, 10, 1<<20, 100, 50*time.Millisecond)
	if err := g.Reserve().GrowDecoded(context.Background(), 101); err == nil {
		t.Fatal("expected refusal")
	}
}
