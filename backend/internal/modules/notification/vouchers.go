package notification

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type Validity = registry.Validity

type validity struct{ coupons *coupon.Module }

func NewValidity(c *coupon.Module) Validity {
	if c == nil {
		panic("notification.NewValidity：coupon 必填")
	}
	return validity{coupons: c}
}

func (v validity) VoucherAvailable(ctx context.Context, buyerID int64, voucherID uuid.UUID) (bool, error) {
	view, err := v.coupons.GetVoucher(ctx, buyerID, voucherID)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return view.Voucher.Status == coupon.VoucherAvailable && !view.Expired, nil
}
