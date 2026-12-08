package tsid

import (
	"sync"
	"time"
)

type generator struct {
	mu     sync.Mutex
	lastMs int64
	seq    int64
}

func (g *generator) next() int64 {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := time.Now().UnixMilli()
	if now < g.lastMs {
		now = g.lastMs
	}
	if now == g.lastMs {
		g.seq++
		if g.seq >= 1<<22 {
			for now <= g.lastMs {
				now = time.Now().UnixMilli()
			}
			g.seq = 0
		}
	} else {
		g.seq = 0
	}
	g.lastMs = now
	return now<<22 | g.seq
}

func NewGenerator() func() int64 {
	g := &generator{}
	return g.next
}
