package fcm

import (
	"context"
	"log/slog"
	"sync"
)

type Call struct {
	Tokens  []string
	Message Message
}

type Fake struct {
	mu     sync.Mutex
	calls  []Call
	script map[string][]Outcome
	log    *slog.Logger
	sent   int
}

func NewFake(log *slog.Logger) *Fake { return &Fake{script: map[string][]Outcome{}, log: log} }

func (f *Fake) Script(token string, outcomes ...Outcome) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.script[token] = append(f.script[token], outcomes...)
}

func (f *Fake) Calls() []Call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Call(nil), f.calls...)
}

func (f *Fake) Delivered() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sent
}

func (f *Fake) Send(ctx context.Context, tokens []string, m Message) ([]Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]Result, 0, len(tokens))
	for _, batch := range Chunks(tokens) {
		f.calls = append(f.calls, Call{Tokens: append([]string(nil), batch...), Message: m})
		for _, t := range batch {
			o := OutcomeSent
			if q := f.script[t]; len(q) > 0 {
				o, f.script[t] = q[0], q[1:]
			}
			if o == OutcomeSent {
				f.sent++
			}
			out = append(out, Result{Token: t, Outcome: o, Detail: "fake"})
		}
	}
	if f.log != nil {
		f.log.InfoContext(ctx, "fcm.fake_push_recorded", "token_count", len(tokens))
	}
	return out, nil
}
