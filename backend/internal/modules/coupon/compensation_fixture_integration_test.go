//go:build integration

package coupon_test

import (
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
)

func (f *fixture) compensationRow(t *testing.T, issuer coupon.Issuer) uuid.UUID {
	t.Helper()
	campaignID, voucherID := uuid.NewV7(), uuid.NewV7()
	issuerType, adminID, storeID := "ADMIN", &issuer.AdminID, (*int64)(nil)
	if issuer.StoreID > 0 {
		issuerType, adminID, storeID = "SELLER", nil, &issuer.StoreID
	}
	if err := f.exec(`INSERT INTO coupon.coupon_campaigns
		(id, title, discount_type, discount_amount, threshold_amount, currency, target_type, store_id, issuer_type, issuer_admin_id, issuer_store_id, start_at, end_at, total_limit, issued_count, status, created_at, updated_at)
		VALUES ($1, '補償', 'CASH', 100, 500, 'TWD', 'COMPENSATION', $2, $3, $4, $5, $6, $7, 1, 1, 'ACTIVE', $6, $6)`,
		campaignID, storeA, issuerType, adminID, storeID, base, base.Add(30*windowLen)); err != nil {
		t.Fatal(err)
	}
	if err := f.exec(`INSERT INTO coupon.coupon_vouchers (id, campaign_id, buyer_id, origin, status, created_at, updated_at)
		VALUES ($1, $2, $3, 'COMPENSATION', 'AVAILABLE', $4, $4)`, voucherID, campaignID, buyer1, base); err != nil {
		t.Fatal(err)
	}
	return campaignID
}
