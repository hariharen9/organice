package engine

import (
	"context"
	"sync"
)

// WorkerPool runs a fixed number of goroutines processing items from an input channel.
type WorkerPool[In any, Out any] struct {
	name    string
	workers int
	process func(context.Context, In) (Out, error)
	onError func(In, error)
}

// NewWorkerPool creates a new worker pool.
func NewWorkerPool[In any, Out any](
	name string,
	workers int,
	process func(context.Context, In) (Out, error),
	onError func(In, error),
) *WorkerPool[In, Out] {
	if workers < 1 {
		workers = 1
	}
	return &WorkerPool[In, Out]{
		name:    name,
		workers: workers,
		process: process,
		onError: onError,
	}
}

// Run starts the worker pool. It reads from input, processes items, and sends
// results to the returned output channel. The output channel is closed when
// all items are processed or the context is cancelled.
func (wp *WorkerPool[In, Out]) Run(ctx context.Context, input <-chan In) <-chan Out {
	output := make(chan Out, wp.workers*2)

	var wg sync.WaitGroup
	for i := 0; i < wp.workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case item, ok := <-input:
					if !ok {
						return
					}
					result, err := wp.process(ctx, item)
					if err != nil {
						if wp.onError != nil {
							wp.onError(item, err)
						}
						continue
					}
					select {
					case output <- result:
					case <-ctx.Done():
						return
					}
				}
			}
		}()
	}

	go func() {
		wg.Wait()
		close(output)
	}()

	return output
}
