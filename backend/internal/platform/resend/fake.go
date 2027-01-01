package resend

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
)

type Sent struct{ Email Email }

type Fake struct {
	mu     sync.Mutex
	sent   []Sent
	keys   map[string]bool
	script map[string][]error
	log    *slog.Logger
}

func NewFake(log *slog.Logger) *Fake {
	return &Fake{keys: map[string]bool{}, script: map[string][]error{}, log: log}
}

func (f *Fake) Script(to string, results ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.script[to] = append(f.script[to], results...)
}

func (f *Fake) Sent() []Sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Sent(nil), f.sent...)
}

func (f *Fake) Send(ctx context.Context, e Email) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w：%w", ErrTransient, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if q := f.script[e.To]; len(q) > 0 {
		err := q[0]
		f.script[e.To] = q[1:]
		if err != nil {
			return err
		}
	}
	if e.IdempotencyKey != "" {
		if f.keys[e.IdempotencyKey] {
			return nil
		}
		f.keys[e.IdempotencyKey] = true
	}
	f.sent = append(f.sent, Sent{Email: e})
	if f.log != nil {
		f.log.InfoContext(ctx, "resend.fake_email_recorded")
	}
	return nil
}
