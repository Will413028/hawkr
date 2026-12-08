package media

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/go-pkg/middleware/grpc/interceptor"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func TestInternalAuthForwardsAccountHeaders(t *testing.T) {
	for _, tc := range []struct {
		name    string
		forward bool
		want    bool
	}{
		{"forward=true 轉發使用者身分", true, true},
		{"forward=false 不轉發（其他 peer client 的語義）", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ic := interceptor.InternalAuthClientInterceptor("invoice-service", tc.forward)
			in := metadata.Pairs("x-account-id", "2642010415", "x-account-type", "2")
			ctx := metadata.NewIncomingContext(context.Background(), in)

			var got metadata.MD
			invoker := func(c context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
				got, _ = metadata.FromOutgoingContext(c)
				return nil
			}
			if err := ic(ctx, "/m/M", nil, nil, nil, invoker); err != nil {
				t.Fatalf("interceptor: %v", err)
			}
			has := len(got.Get("x-account-id")) > 0 && got.Get("x-account-id")[0] == "2642010415"
			if has != tc.want {
				t.Fatalf("x-account-id 轉發=%v, want %v（md=%v）", has, tc.want, got)
			}
		})
	}
}

func TestNewClientUsesAccountForwarding(t *testing.T) {
	src, err := os.ReadFile("client.go")
	if err != nil {
		t.Fatalf("read client.go: %v", err)
	}
	if !strings.Contains(string(src), `InternalAuthClientInterceptor("invoice-service", true)`) {
		t.Fatal(`media peer client 沒有傳 forwardAccountHeaders=true：` +
			`FinalizeEvidence 會每次都回「資產不存在」，而端點 18 因此永遠存不了草稿`)
	}
}
