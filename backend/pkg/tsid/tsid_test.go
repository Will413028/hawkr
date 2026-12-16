package tsid

import (
	"sort"
	"sync"
	"testing"
	"time"
)

func TestGenerator_SequenceOverflowRollsToNextMillisecond(t *testing.T) {
	done := make(chan struct{})
	var (
		seedID, firstID, secondID, thirdID int64
		lastMsAtStart                      int64
	)

	go func() {
		defer close(done)

		g := &generator{}
		seedID = g.next()
		lastMsAtStart = seedID >> 22

		g.seq = (1 << 22) - 2

		firstID = g.next()
		secondID = g.next()
		thirdID = g.next()
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for sequence overflow rollover — busy-wait loop may be stuck")
	}

	firstTs := firstID >> 22
	secondTs := secondID >> 22
	thirdTs := thirdID >> 22

	if firstTs != lastMsAtStart {
		t.Fatalf("pre-overflow call: expected timestamp %d, got %d", lastMsAtStart, firstTs)
	}
	if secondTs <= lastMsAtStart {
		t.Fatalf("overflow call did not roll to a later millisecond: lastMsAtStart=%d secondTs=%d", lastMsAtStart, secondTs)
	}
	secondSeq := secondID & ((1 << 22) - 1)
	if secondSeq != 0 {
		t.Fatalf("expected seq to reset to 0 right after overflow, got %d", secondSeq)
	}

	if thirdTs < secondTs {
		t.Fatalf("timestamp regressed after overflow: secondTs=%d thirdTs=%d", secondTs, thirdTs)
	}
	if thirdID <= secondID {
		t.Fatalf("id not strictly increasing across overflow boundary: secondID=%d thirdID=%d", secondID, thirdID)
	}
	if thirdTs == secondTs {
		thirdSeq := thirdID & ((1 << 22) - 1)
		if thirdSeq != 1 {
			t.Fatalf("expected seq=1 for the call right after rollover (same ms as secondTs), got %d", thirdSeq)
		}
	}

	if firstID == secondID || secondID == thirdID || firstID == thirdID {
		t.Fatalf("ids not unique across overflow boundary: first=%d second=%d third=%d", firstID, secondID, thirdID)
	}
}

func TestNewGenerator_SingleGeneratorRapidCallsUnique(t *testing.T) {
	gen := NewGenerator()

	const n = 100_000
	ids := make(map[int64]struct{}, n)
	for i := 0; i < n; i++ {
		id := gen()
		if _, dup := ids[id]; dup {
			t.Fatalf("duplicate id %d at call %d", id, i)
		}
		ids[id] = struct{}{}
	}

	if len(ids) != n {
		t.Fatalf("expected %d unique ids, got %d", n, len(ids))
	}
}

func TestNewGenerator_NonDecreasing(t *testing.T) {
	gen := NewGenerator()

	const n = 100_000
	prev := gen()
	for i := 1; i < n; i++ {
		cur := gen()
		if cur <= prev {
			t.Fatalf("id not strictly increasing at call %d: prev=%d cur=%d", i, prev, cur)
		}
		prev = cur
	}
}

func TestNewGenerator_ConcurrentUnique(t *testing.T) {
	gen := NewGenerator()

	const goroutines = 50
	const perGoroutine = 2000

	results := make([][]int64, goroutines)
	var wg sync.WaitGroup
	wg.Add(goroutines)
	for g := 0; g < goroutines; g++ {
		go func(idx int) {
			defer wg.Done()
			batch := make([]int64, perGoroutine)
			for i := 0; i < perGoroutine; i++ {
				batch[i] = gen()
			}
			results[idx] = batch
		}(g)
	}
	wg.Wait()

	seen := make(map[int64]struct{}, goroutines*perGoroutine)
	for _, batch := range results {
		for _, id := range batch {
			if _, dup := seen[id]; dup {
				t.Fatalf("duplicate id %d across goroutines", id)
			}
			seen[id] = struct{}{}
		}
	}

	total := goroutines * perGoroutine
	if len(seen) != total {
		t.Fatalf("expected %d unique ids across goroutines, got %d", total, len(seen))
	}
}

func TestNewGenerator_TimestampSanity(t *testing.T) {
	gen := NewGenerator()

	before := time.Now().UnixMilli()
	id := gen()
	after := time.Now().UnixMilli()

	ts := id >> 22
	const toleranceMs = 50
	if ts < before-toleranceMs || ts > after+toleranceMs {
		t.Fatalf("timestamp portion %d out of expected range [%d, %d] (+/- %dms)", ts, before, after, toleranceMs)
	}
}

func TestNewGenerator_SortedOrderMatchesCallOrder(t *testing.T) {
	gen := NewGenerator()

	const n = 10_000
	ids := make([]int64, n)
	for i := 0; i < n; i++ {
		ids[i] = gen()
	}

	sorted := make([]int64, n)
	copy(sorted, ids)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	for i := range ids {
		if ids[i] != sorted[i] {
			t.Fatalf("call-order sequence diverges from sorted order at index %d: ids[i]=%d sorted[i]=%d", i, ids[i], sorted[i])
		}
	}
}
