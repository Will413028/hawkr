package syncutil

import (
	"context"
	"sync"
)

type Item[Param, Result any] struct {
	Param  Param
	Result Result
	Err    error
}

func RunPool[Param, Result any](
	ctx context.Context,
	items []Param,
	workerCount int,
	handler func(context.Context, Param) (Result, error),
) []Item[Param, Result] {
	if workerCount <= 0 {
		workerCount = 1
	}
	if workerCount > len(items) {
		workerCount = len(items)
	}

	results := make([]Item[Param, Result], len(items))
	for i, p := range items {
		results[i].Param = p
	}
	if workerCount == 0 {
		return results
	}

	dispatched := make([]bool, len(items))
	jobs := make(chan int)
	go func() {
		defer close(jobs)
		for i := range items {
			select {
			case <-ctx.Done():
				return
			case jobs <- i:
				dispatched[i] = true
			}
		}
	}()

	var wg sync.WaitGroup
	wg.Add(workerCount)
	for w := 0; w < workerCount; w++ {
		go func() {
			defer wg.Done()
			for idx := range jobs {
				idx := idx
				var res Result
				err := recoverPanic(ctx, func() error {
					r, err := handler(ctx, items[idx])
					res = r
					return err
				}, nil)
				results[idx].Result = res
				results[idx].Err = err
			}
		}()
	}
	wg.Wait()

	for i, ok := range dispatched {
		if !ok {
			results[i].Err = ctx.Err()
		}
	}
	return results
}
