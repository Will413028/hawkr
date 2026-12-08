package amego

import (
	"errors"
	"testing"

	gobreaker "github.com/sony/gobreaker/v2"
)

func TestBreakerFor_PerIssuerIsolation(t *testing.T) {
	c := &HTTPClient{
		perIssuer:  make(map[int64]*gobreaker.CircuitBreaker[[]byte]),
		breakerSet: DefaultBreakerSettings(),
	}

	a := c.breakerFor(101)
	b := c.breakerFor(102)
	if a == b {
		t.Fatal("不同 issuer 必須拿到不同的斷路器")
	}
	if again := c.breakerFor(101); again != a {
		t.Fatal("同一個 issuer 必須拿到同一顆（否則連敗計數每次歸零、永遠跳不起來）")
	}

	boom := &APIError{Endpoint: "/json/f0401", Code: "10", Class: ClassRetryable, Kind: ErrorKindProvider, KnownCode: true}
	for i := uint32(0); i < DefaultBreakerSettings().Failures; i++ {
		_, _ = a.Execute(func() ([]byte, error) { return nil, boom })
	}
	if a.State() != gobreaker.StateOpen {
		t.Fatalf("issuer 101 連敗 %d 次應開路，實得 %v", DefaultBreakerSettings().Failures, a.State())
	}

	if b.State() != gobreaker.StateClosed {
		t.Errorf("issuer 102 不該被 101 拖累，實得 %v", b.State())
	}
	if _, err := b.Execute(func() ([]byte, error) { return []byte("ok"), nil }); err != nil {
		t.Errorf("issuer 102 應該還能正常呼叫，實得 %v", err)
	}
}

func TestGlobalBreakerExcludesPerStoreOpen(t *testing.T) {
	excluded := func(err error) bool {
		if errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, gobreaker.ErrTooManyRequests) {
			return true
		}
		return isExcludedFromBreaker(err)
	}
	if !excluded(gobreaker.ErrOpenState) {
		t.Error("per-store 開路必須被全域排除")
	}
	if !excluded(gobreaker.ErrTooManyRequests) {
		t.Error("per-store half-open 限流必須被全域排除")
	}
	upstream := &APIError{Endpoint: "/json/f0401", Code: "10", Class: ClassRetryable, Kind: ErrorKindProvider, KnownCode: true}
	if excluded(upstream) {
		t.Error("真正的上游故障必須計入全域，否則全域斷路器形同虛設")
	}
}
