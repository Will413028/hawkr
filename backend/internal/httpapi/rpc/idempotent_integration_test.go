//go:build integration

package rpc

import (
	"context"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type errorView struct {
	message  string
	locale   string
	sentence string
	reason   string
	metadata map[string]string
	code     connect.Code
}

func viewOf(t *testing.T, ctx context.Context, err error) errorView {
	t.Helper()
	ce := ConnectError(ctx, err)
	v := errorView{message: ce.Message(), code: ce.Code()}
	for _, d := range ce.Details() {
		m, derr := d.Value()
		if derr != nil {
			t.Fatal(derr)
		}
		switch x := m.(type) {
		case *errdetails.LocalizedMessage:
			if v.sentence != "" {
				t.Fatalf("同一個錯誤有兩個 LocalizedMessage：%q 與 %q", v.sentence, x.GetMessage())
			}
			v.locale, v.sentence = x.GetLocale(), x.GetMessage()
		case *errdetails.ErrorInfo:
			v.reason, v.metadata = x.GetReason(), x.GetMetadata()
		}
	}
	return v
}

func TestAReplayedBusinessErrorIsRecomposedInTheCurrentRequestLocale(t *testing.T) {
	d := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: idempotency.Schema, Dir: idempotency.Migrations()}))
	store := idempotency.NewStore(idempotency.Deps{DB: d, Now: time.Now})
	key := idempotency.Key{StoreID: idfixture.Store(9), Method: "/hawkr.catalog.v1alpha1.SellerCatalogAppService/AdjustStock", RequestID: uuid.NewV4()}
	hash := make([]byte, 32)
	zhCtx := uitext.WithLocale(context.Background(), uitext.ZhTW)
	enCtx := uitext.WithLocale(context.Background(), uitext.EN)
	calls := 0
	do := func(context.Context) (*wrapperspb.StringValue, error) {
		calls++
		return nil, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the same request is still being processed").WithReason(apperr.ReasonRequestInProgress).WithMetadata("attempt", "1")
	}
	_, first, err := Idempotent(zhCtx, store, key, hash, newString, do)
	if err == nil || first.Replayed {
		t.Fatalf("第一次 = %v %+v，預期未重播的業務錯誤", err, first)
	}
	firstView := viewOf(t, zhCtx, err)
	if firstView.locale != "zh-TW" || firstView.sentence != "相同的請求仍在處理中，請稍後再試。" {
		t.Fatalf("第一次 zh-TW 句子 = %q %q", firstView.locale, firstView.sentence)
	}
	_, second, err := Idempotent(enCtx, store, key, hash, newString, do)
	if err == nil || !second.Replayed || calls != 1 {
		t.Fatalf("重送 = %v %+v calls=%d，預期重播而不再執行", err, second, calls)
	}
	secondView := viewOf(t, enCtx, err)
	if secondView.locale != "en" || secondView.sentence != "The same request is still being processed. Please try again shortly." {
		t.Errorf("重播的 en 句子 = %q %q", secondView.locale, secondView.sentence)
	}
	if secondView.reason != firstView.reason || secondView.reason != "REQUEST_IN_PROGRESS" || secondView.metadata["attempt"] != "1" || secondView.code != firstView.code {
		t.Errorf("重播的 reason／metadata／code = %+v，第一次 %+v", secondView, firstView)
	}
	if secondView.message != firstView.message || secondView.message != "the same request is still being processed" {
		t.Errorf("Status.message 第一次 %q、重播 %q，預期相同的英文開發者訊息", firstView.message, secondView.message)
	}
}
