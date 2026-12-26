//go:build integration

package ordering

import (
	"context"
	"strconv"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

type memberVoucher struct {
	checkout      ConfirmCheckoutInput
	qualification fulfillmentOrder
}

func (f *lifecycleFixture) claimMemberVoucher(t *testing.T, key string) memberVoucher {
	t.Helper()
	ctx := context.Background()
	qualification := f.paidOrder(t, key, nil, 1)
	shipped := f.ship(t, qualification)
	f.setNow(shipped.CompletionDueAt)
	if err := f.ordering.CompleteDueOrders(ctx); err != nil {
		t.Fatal(err)
	}
	owner, storeID := qualification.Owner, qualification.StoreID
	opts, err := f.shippings.ShippingOptions(ctx, storeID)
	if err != nil || len(opts) == 0 {
		t.Fatal(err)
	}
	opt := strconv.FormatInt(opts[0].ID, 10)
	camp, err := f.coupon.CreateCampaign(ctx, coupon.CreateCampaignInput{
		CampaignSpec: coupon.CampaignSpec{
			Title: "會員券", DiscountType: coupon.DiscountCash, DiscountAmount: 50, ThresholdAmount: 100,
			StartAt: f.now.Add(-time.Hour), EndAt: f.now.Add(24 * time.Hour),
		},
		StoreID: storeID, TargetType: coupon.TargetMember, Issuer: coupon.Issuer{StoreID: storeID}, Currency: "TWD",
	})
	if err != nil {
		t.Fatal(err)
	}
	if camp.Status == coupon.StatusDraft {
		if err := f.coupon.PublishCampaign(ctx, camp.ID); err != nil {
			t.Fatal(err)
		}
	}
	spent, err := f.ordering.StoresWithSpending(ctx, owner.BuyerID)
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := f.coupon.Claim(ctx, camp.ID, owner.BuyerID, coupon.NewMemberStores(owner.BuyerID, spent))
	if err != nil {
		t.Fatal(err)
	}
	voucherID := claimed.Voucher.ID
	return memberVoucher{qualification: qualification, checkout: ConfirmCheckoutInput{
		Owner:          owner,
		IdempotencyKey: key + "-voucher",
		Items:          []CheckoutItemInput{{SkuID: qualification.SkuID, Quantity: 1, ExpectedUnitPrice: 500, ExpectedCurrency: "TWD"}},
		VoucherID:      &voucherID,
		ReceiverName:   "王小明",
		ReceiverPhone:  "0912345678",
		Destination:    checkoutTWDest(),
		StoreSelections: []ConfirmStoreSelection{
			{StoreID: storeID, ShippingOptionHandle: opt, ExpectedShippingFee: 60, ExpectedShippingCurrency: "TWD"},
		},
	}}
}

func (f *lifecycleFixture) refundInFull(t *testing.T, o fulfillmentOrder) {
	t.Helper()
	if _, err := f.d.Pool().Exec(context.Background(), `INSERT INTO ordering.return_requests (id, order_id, request_id, status, reason_code, requested_at, respond_due_at, received_at, refund_amount, closed_at) VALUES ($1, $2, gen_random_uuid(), 'RECEIVED', 'DEFECTIVE', $3, $3, $3, $4, $3)`, uuid.NewV7(), o.ID, f.now, o.Amount); err != nil {
		t.Error(err)
	}
}

func (f *lifecycleFixture) wantMemberVoucherRefused(t *testing.T, v memberVoucher) {
	t.Helper()
	_, err := f.ordering.ConfirmCheckout(context.Background(), v.checkout)
	if checkoutReasonOf(err) != apperr.ReasonCouponNotEligible {
		t.Fatalf("ConfirmCheckout err = %v，預期理由 %s", err, apperr.ReasonCouponNotEligible)
	}
	if st := f.voucherStatus(t, *v.checkout.VoucherID); st != "AVAILABLE" {
		t.Fatalf("voucher status = %s, want AVAILABLE", st)
	}
}

func TestCheckoutRefusesAMemberVoucherClaimedBeforeTheBuyerLostEligibility(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	v := f.claimMemberVoucher(t, "mv-lost")
	f.refundInFull(t, v.qualification)
	f.wantMemberVoucherRefused(t, v)
}

func TestCheckoutReadsEligibilityAgainWhenItsTransactionIsRerun(t *testing.T) {
	t.Parallel()
	f := setupLifecycleFixture(t, 2026, 2027)
	v := f.claimMemberVoucher(t, "mv-rerun")
	testdb.BetweenAttempts(t, f.d, "ordering.checkouts", "40001", func() { f.refundInFull(t, v.qualification) })
	f.wantMemberVoucherRefused(t, v)
}
