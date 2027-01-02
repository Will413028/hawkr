//go:build integration

package refusal_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1/catalogv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1/couponv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/crm/v1/crmv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/delegation/v1/delegationv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/media/v1/mediav1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1/procurementv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1/sellerv1connect"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/orderfixture"
)

func (w *world) sellerApp() sellerv1connect.SellerAppServiceClient {
	return sellerv1connect.NewSellerAppServiceClient(w.http, w.base)
}

func (w *world) catalogApp() catalogv1connect.SellerCatalogAppServiceClient {
	return catalogv1connect.NewSellerCatalogAppServiceClient(w.http, w.base)
}

func (w *world) couponApp() couponv1connect.CouponAppServiceClient {
	return couponv1connect.NewCouponAppServiceClient(w.http, w.base)
}

func (w *world) crmApp() crmv1connect.CrmAppServiceClient {
	return crmv1connect.NewCrmAppServiceClient(w.http, w.base)
}

func (w *world) delegationApp() delegationv1connect.DelegationAppServiceClient {
	return delegationv1connect.NewDelegationAppServiceClient(w.http, w.base)
}

func (w *world) mediaApp() mediav1connect.MediaAppServiceClient {
	return mediav1connect.NewMediaAppServiceClient(w.http, w.base)
}

func (w *world) sellerProcurement() procurementv1connect.SellerProcurementAppServiceClient {
	return procurementv1connect.NewSellerProcurementAppServiceClient(w.http, w.base)
}

func (w *world) completedOrder(t *testing.T, buyer, seller actor) string {
	t.Helper()
	id, err := orderfixture.Insert(context.Background(), w.d, orderfixture.Order{
		StoreID: seller.store, BuyerID: buyer.buyer, Payable: 460, Status: "COMPLETED", CompletedAt: time.Now().Add(-time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	return w.text(t, "SELECT order_no FROM ordering.orders WHERE id = $1", id)
}

func (w *world) leafCategory(t *testing.T) ids.CategoryID {
	t.Helper()
	return ids.From[ids.CategoryID](parsed(t, w.text(t, "SELECT id::text FROM catalog.categories WHERE parent_id IS NOT NULL ORDER BY id LIMIT 1")))
}

func storeKey(a actor) string { return fmt.Sprint(a.store) }

func buyerKey(a actor) string { return fmt.Sprint(a.buyer) }

func must[T any](t *testing.T, v T, err error) T {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func ownerOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("甲自己的呼叫要成功：%v", err)
	}
}
