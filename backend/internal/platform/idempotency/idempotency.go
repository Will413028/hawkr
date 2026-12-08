package idempotency

import (
	"crypto/sha256"
	"fmt"
	"hash"
)

type Hasher struct{ h hash.Hash }

func New() *Hasher { return &Hasher{h: sha256.New()} }

func (b *Hasher) Put(parts ...string) {
	for _, p := range parts {
		_, _ = fmt.Fprintf(b.h, "%d:%s|", len(p), p)
	}
}

func (b *Hasher) Sum() []byte { return b.h.Sum(nil) }

func Hash(parts ...string) []byte {
	b := New()
	b.Put(parts...)
	return b.Sum()
}
