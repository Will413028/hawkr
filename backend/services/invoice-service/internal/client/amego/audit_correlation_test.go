package amego

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/go-pkg/middleware/grpc/interceptor"
)

func TestEnsureCorrelationID_SeedsWhenContextHasNothing(t *testing.T) {
	got := interceptor.CorrelationIDFromContext(ensureCorrelationID(context.Background()))
	if got == "" {
		t.Fatal("空 ctx 沒有被種進 correlation id —— 排程路徑的稽核列會恆為 NULL，" +
			"而 ProviderExchangeItem.request_id 與 last_request_id 兩個對外欄位以它為唯一來源")
	}
}

func TestEnsureCorrelationID_KeepsExisting(t *testing.T) {
	ctx := interceptor.WithCorrelationID(context.Background(), "req-abc")
	if got := interceptor.CorrelationIDFromContext(ensureCorrelationID(ctx)); got != "req-abc" {
		t.Fatalf("correlation id 被覆蓋成 %q，應保留 req-abc", got)
	}
}

func TestEnsureCorrelationID_DistinctPerCall(t *testing.T) {
	a := interceptor.CorrelationIDFromContext(ensureCorrelationID(context.Background()))
	b := interceptor.CorrelationIDFromContext(ensureCorrelationID(context.Background()))
	if a == b {
		t.Fatalf("兩次呼叫拿到同一個 id %q", a)
	}
}
