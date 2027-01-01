//go:build integration

package buyer_test

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1alpha1"
	buyerconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1alpha1/buyerv1alpha1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	identitypb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/identity/v1alpha1"
	identityconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/identity/v1alpha1/identityv1alpha1connect"
	sellerpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	sellerconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1/sellerv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) suspend(t *testing.T) moderation.BuyerMeasure {
	t.Helper()
	res, err := f.moderation.CreateBuyerMeasure(context.Background(), moderation.CreateBuyerMeasureInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(1), Action: "test"}, BuyerID: f.buyerID, Kind: moderation.AccountSuspension, Category: policy.Harassment,
		Severity: string(moderation.SeverityHigh), Statement: "騷擾其他買家", Period: moderation.BuyerMeasurePeriod{UntilLifted: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	return res.Measure
}

func (f *fixture) relogin(t *testing.T) {
	t.Helper()
	tok, err := f.id.DevSession(context.Background(), f.accountID)
	if err != nil {
		t.Fatal(err)
	}
	f.buyerToken = tok
	f.app = buyerconnect.NewBuyerAppServiceClient(f.http, f.base, clientOptions(tok)...)
	f.identity = identityconnect.NewIdentityAppServiceClient(f.http, f.base, clientOptions(tok)...)
}

func TestSuspendedAccountHasRestrictedAccess(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	s, err := f.identity.GetSession(ctx, connect.NewRequest(&identitypb.GetSessionRequest{}))
	if err != nil || s.Msg.GetSuspension() != nil {
		t.Fatalf("未停權的 GetSession = %v, %v", s, err)
	}
	before := time.Now().Add(-time.Minute)
	measure := f.suspend(t)
	if _, err := f.identity.GetSession(ctx, connect.NewRequest(&identitypb.GetSessionRequest{})); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("停權後原 session = %v，預期 unauthenticated", err)
	}
	f.relogin(t)
	s, err = f.identity.GetSession(ctx, connect.NewRequest(&identitypb.GetSessionRequest{}))
	if err != nil || s.Msg.GetAccount().GetId() == "" || s.Msg.GetSuspension() == nil || s.Msg.GetSuspension().GetSuspendedAt().AsTime().Before(before) {
		t.Fatalf("停權的 GetSession = %v, %v，預期成功並顯示停權中", s, err)
	}
	if x := s.Msg.GetSuspension(); x.GetReason() != "騷擾其他買家" || x.GetCategory() != commonpb.PolicyCategory_POLICY_CATEGORY_HARASSMENT {
		t.Fatalf("停權的理由與類別 = %v", x)
	}
	if _, err := f.app.ListAddresses(ctx, connect.NewRequest(&pb.ListAddressesRequest{})); err != nil {
		t.Fatalf("停權的帳號讀取 = %v", err)
	}
	public := sellerconnect.NewSellerPublicServiceClient(f.http, f.base, clientOptions(f.buyerToken)...)
	if _, err := public.GetSellerAgreements(ctx, connect.NewRequest(&sellerpb.GetSellerAgreementsRequest{})); err != nil {
		t.Fatalf("停權的帳號呼叫公開方法 = %v", err)
	}
	_, err = f.app.AddFavorite(ctx, connect.NewRequest(&pb.AddFavoriteRequest{ProductId: "0190a000-0000-7000-8000-000000000011"}))
	wantCode(t, err, connect.CodePermissionDenied, "ACCOUNT_SUSPENDED")
	_, err = f.app.CreateAddress(ctx, connect.NewRequest(&pb.CreateAddressRequest{Address: address("王小明收件人")}))
	wantCode(t, err, connect.CodePermissionDenied, "ACCOUNT_SUSPENDED")

	if _, err := f.moderation.RevokeBuyerMeasure(ctx, moderation.RevokeBuyerMeasureInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(1), Action: "test"}, MeasureID: measure.ID, ExpectedVersion: measure.Version, Reason: moderation.RevokeAdminCorrection,
	}); err != nil {
		t.Fatal(err)
	}
	s, err = f.identity.GetSession(ctx, connect.NewRequest(&identitypb.GetSessionRequest{}))
	if err != nil || s.Msg.GetSuspension() != nil {
		t.Fatalf("解除後的 GetSession = %v, %v", s, err)
	}
	if _, err := f.app.CreateAddress(ctx, connect.NewRequest(&pb.CreateAddressRequest{Address: address("王小明收件人")})); err != nil {
		t.Fatalf("解除後的寫入 = %v", err)
	}
}

func TestSuspendedAccountCanDeleteItself(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.suspend(t)
	f.relogin(t)
	resp, err := f.identity.DeleteAccount(context.Background(), connect.NewRequest(&identitypb.DeleteAccountRequest{}))
	if err != nil || resp.Msg.GetState() != identitypb.DeleteAccountResponse_DELETION_STATE_DELETED {
		t.Fatalf("停權的帳號刪帳 = %v, %v", resp, err)
	}
	if account, err := f.id.Account(context.Background(), f.accountID); err != nil || !account.Deleted {
		t.Fatalf("account=%+v err=%v", account, err)
	}
}
