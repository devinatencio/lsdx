package pool

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
)

func TestRunCoversEveryIndex(t *testing.T) {
	const n = 500
	var hits [n]atomic.Int32
	if err := Run(context.Background(), 4, n, func(_ context.Context, i int) error {
		hits[i].Add(1)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for i := range hits {
		if got := hits[i].Load(); got != 1 {
			t.Fatalf("index %d ran %d times", i, got)
		}
	}
}

func TestRunInlineBelowThreshold(t *testing.T) {
	var count atomic.Int64
	err := Run(context.Background(), 8, Threshold-1, func(_ context.Context, _ int) error {
		count.Add(1)
		return nil
	})
	if err != nil || count.Load() != Threshold-1 {
		t.Fatalf("err=%v count=%d", err, count.Load())
	}
}

func TestRunPropagatesError(t *testing.T) {
	sentinel := errors.New("boom")
	var count atomic.Int64
	err := Run(context.Background(), 2, 200, func(_ context.Context, i int) error {
		count.Add(1)
		if i == 10 {
			return sentinel
		}
		return nil
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("err=%v", err)
	}
	if count.Load() > 200 {
		t.Fatal("work ran past the index range")
	}
}

func TestRunCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Run(ctx, 4, 100, func(context.Context, int) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
}

func TestRunZero(t *testing.T) {
	if err := Run(context.Background(), 4, 0, func(context.Context, int) error {
		t.Fatal("must not run")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultWorkers(t *testing.T) {
	for _, tc := range []struct{ ncpu, want int }{
		{-1, 1}, {0, 1}, {1, 1}, {4, 4}, {8, 8}, {64, 8},
	} {
		if got := DefaultWorkers(tc.ncpu); got != tc.want {
			t.Errorf("DefaultWorkers(%d)=%d want %d", tc.ncpu, got, tc.want)
		}
	}
}
