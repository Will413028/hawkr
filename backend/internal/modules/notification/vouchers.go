package notification

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type validity struct{ coupons *coupon.Module }

func newValidity(c *coupon.Module) registry.Validity {
	return validity{coupons: c}
}

func (v validity) VoucherAvailable(ctx context.Context, buyerID ids.BuyerID, voucherID ids.VoucherID) (bool, error) {
	view, err := v.coupons.GetVoucher(ctx, buyerID, voucherID)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return view.Voucher.Status == coupon.VoucherAvailable && !view.Expired, nil
}
