//go:build integration

package seller_test

import (
	"context"
	"testing"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	sellerconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1/sellerv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
)

func mustAgreementURL(t testing.TB, ref string) string {
	t.Helper()
	u, err := characterize.WebOrigin(t).URL(ref)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestPublicReadsHideAStoreThatIsNotExposable(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	opened := f.apply(t)
	_, err := f.public.GetStore(ctx, connect.NewRequest(&pb.GetStoreRequest{StoreCode: opened.GetStoreCode()}))
	known := wantCode(t, err, connect.CodeNotFound, "")
	_, err = f.public.GetStore(ctx, connect.NewRequest(&pb.GetStoreRequest{StoreCode: opened.GetId()}))
	wantCode(t, err, connect.CodeInvalidArgument, "")
	_, err = f.public.GetStore(ctx, connect.NewRequest(&pb.GetStoreRequest{StoreCode: "999999999"}))
	if unknown := wantCode(t, err, connect.CodeNotFound, ""); unknown != known {
		t.Fatalf("不公開（%q）與不存在（%q）的錯誤不同", known, unknown)
	}
	_, err = f.public.GetStore(ctx, connect.NewRequest(&pb.GetStoreRequest{StoreCode: "not-a-code"}))
	if field := wantCode(t, err, connect.CodeInvalidArgument, ""); field != "store_code" {
		t.Fatalf("field=%q", field)
	}
	cards, err := f.public.BatchGetStores(ctx, connect.NewRequest(&pb.BatchGetStoresRequest{Ids: []string{opened.GetId(), uuid.NewV7().String()}}))
	if err != nil || len(cards.Msg.GetStores()) != 0 {
		t.Fatalf("從沒通過認證的店家不該有卡片：%v err=%v", cards, err)
	}
}

func TestRecordProductViewSucceedsWithoutCountingAProductThatDoesNotExist(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	for _, client := range []sellerconnect.SellerPublicServiceClient{f.public, f.signedIn} {
		if _, err := client.RecordProductView(ctx, connect.NewRequest(&pb.RecordProductViewRequest{ProductId: "0194f1e0-0000-7000-8000-000000000042"})); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.dbCount(t, "SELECT count(*) FROM catalog.product_views"); got != 0 {
		t.Fatalf("rows=%d, want 0", got)
	}
}

func TestGetSellerAgreementsNeedsNoLogin(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	anon, err := f.public.GetSellerAgreements(ctx, connect.NewRequest(&pb.GetSellerAgreementsRequest{}))
	if err != nil {
		t.Fatalf("未登入：%v", err)
	}
	signed, err := f.signedIn.GetSellerAgreements(ctx, connect.NewRequest(&pb.GetSellerAgreementsRequest{}))
	if err != nil {
		t.Fatalf("已登入：%v", err)
	}
	if !proto.Equal(anon.Msg, signed.Msg) {
		t.Fatalf("登入與否不同：%v / %v", anon.Msg, signed.Msg)
	}
	got := anon.Msg.GetAgreements()
	if len(got) != len(model.AgreementKinds()) {
		t.Fatalf("agreements=%v", got)
	}
	for i, k := range model.AgreementKinds() {
		cur, _ := model.CurrentAgreement(k)
		a := got[i]
		if a.GetKind() != rpc.EnumToProto[pb.AgreementKind](k) || a.GetVersion() != cur.Version || a.GetUrl() != mustAgreementURL(t, cur.URL) {
			t.Errorf("[%d] %v 與常數表 %s=%+v 不一致", i, a, k, cur)
		}
	}
}
