package live

import "time"

type Backoff struct {
	Base, Max time.Duration

	Rand func() float64
	n    int
}

func (b *Backoff) Next() time.Duration {
	d := b.Max
	if b.n < 62 {
		if shifted := b.Base << b.n; shifted > 0 && shifted < b.Max {
			d = shifted
		}
	}
	b.n++
	return time.Duration(float64(d) * (0.5 + 0.5*b.Rand()))
}

func (b *Backoff) Reset() { b.n = 0 }
