// Package pool runs indexed work with a fixed goroutine ceiling.
//
// It exists so that scanning and content detection share one implementation of
// the rules that matter: bounded concurrency, context cancellation between
// items, and no goroutine per item.
package pool

import (
	"context"
	"sync/atomic"

	"golang.org/x/sync/errgroup"
)

// Threshold is the item count below which running inline is cheaper than
// starting workers at all.
const Threshold = 64

// Run calls fn for every index in [0,n) with at most workers goroutines. The
// first error cancels the remaining work and is returned.
func Run(ctx context.Context, workers, n int, fn func(context.Context, int) error) error {
	if n <= 0 {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if workers <= 1 || n < Threshold {
		for i := 0; i < n; i++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := fn(ctx, i); err != nil {
				return err
			}
		}
		return nil
	}
	if workers > n {
		workers = n
	}
	var next atomic.Int64
	g, gctx := errgroup.WithContext(ctx)
	for w := 0; w < workers; w++ {
		g.Go(func() error {
			for {
				i := int(next.Add(1)) - 1
				if i >= n {
					return nil
				}
				if err := gctx.Err(); err != nil {
					return err
				}
				if err := fn(gctx, i); err != nil {
					return err
				}
			}
		})
	}
	return g.Wait()
}

// DefaultWorkers is the shared concurrency policy: small, because directory
// metadata saturates local storage long before the CPU does.
func DefaultWorkers(ncpu int) int {
	if ncpu > 8 {
		return 8
	}
	if ncpu < 1 {
		return 1
	}
	return ncpu
}
