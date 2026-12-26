package events

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

var ErrNoSubscriber = errors.New("events：這個事件必須有訂閱者，卻沒有")

var ErrNoTransaction = errors.New("events：Publish 必須在 db.InTx 內呼叫")

type handler func(context.Context, any) error

type named struct {
	name string
	fn   handler
}

type Bus struct {
	mu       sync.RWMutex
	handlers map[reflect.Type][]named
}

func NewBus() *Bus {
	return &Bus{handlers: map[reflect.Type][]named{}}
}

func Subscribe[E any](b *Bus, h func(context.Context, E) error) {
	subscribe(b, "", h)
}

func SubscribeNamed[E any](b *Bus, name string, h func(context.Context, E) error) {
	if name == "" {
		panic("events：SubscribeNamed 的名稱不可為空")
	}
	subscribe(b, name, h)
}

func subscribe[E any](b *Bus, name string, h func(context.Context, E) error) {
	t := reflect.TypeFor[E]()
	if t.Kind() == reflect.Interface {
		panic(fmt.Sprintf("events：事件型別 %s 必須是具體型別", t))
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[t] = append(b.handlers[t], named{name: name, fn: func(ctx context.Context, e any) error {
		return h(ctx, e.(E))
	}})
}

func Publish[E any](ctx context.Context, b *Bus, e E) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return ErrNoTransaction
	}
	b.mu.RLock()
	hs := b.handlers[reflect.TypeFor[E]()]
	b.mu.RUnlock()
	for _, h := range hs {
		if err := h.fn(ctx, e); err != nil {
			return fmt.Errorf("events：處理 %T：%w", e, err)
		}
	}
	return nil
}

func PublishRequired[E any](ctx context.Context, b *Bus, e E, name string, more ...string) error {
	for _, required := range append([]string{name}, more...) {
		if !hasNamed[E](b, required) {
			return fmt.Errorf("%w：%T 沒有名為 %q 的 handler", ErrNoSubscriber, e, required)
		}
	}
	return Publish(ctx, b, e)
}

func HasNamed[E any](b *Bus, name string) bool { return hasNamed[E](b, name) }

func (b *Bus) Named() []string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	var out []string
	for t, hs := range b.handlers {
		for _, h := range hs {
			if h.name != "" {
				out = append(out, t.PkgPath()+"."+t.Name()+" "+h.name)
			}
		}
	}
	slices.Sort(out)
	return out
}

func hasNamed[E any](b *Bus, name string) bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, h := range b.handlers[reflect.TypeFor[E]()] {
		if h.name == name {
			return true
		}
	}
	return false
}
