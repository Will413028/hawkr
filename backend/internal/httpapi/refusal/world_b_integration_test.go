//go:build integration

package refusal_test

import (
	"context"
	"fmt"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1/catalogv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1alpha1/couponv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/crm/v1alpha1/crmv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/delegation/v1alpha1/delegationv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/media/v1alpha1/mediav1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1alpha1/procurementv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1/sellerv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/testkit/orderfixture"
)

func (w *world) sellerApp() sellerv1alpha1connect.SellerAppServiceClient {
	return sellerv1alpha1connect.NewSellerAppServiceClient(w.http, w.base)
}

func (w *world) catalogApp() catalogv1alpha1connect.SellerCatalogAppServiceClient {
	return catalogv1alpha1connect.NewSellerCatalogAppServiceClient(w.http, w.base)
}

func (w *world) couponApp() couponv1alpha1connect.CouponAppServiceClient {
	return couponv1alpha1connect.NewCouponAppServiceClient(w.http, w.base)
}

func (w *world) crmApp() crmv1alpha1connect.CrmAppServiceClient {
	return crmv1alpha1connect.NewCrmAppServiceClient(w.http, w.base)
}

func (w *world) delegationApp() delegationv1alpha1connect.DelegationAppServiceClient {
	return delegationv1alpha1connect.NewDelegationAppServiceClient(w.http, w.base)
}

func (w *world) mediaApp() mediav1alpha1connect.MediaAppServiceClient {
	return mediav1alpha1connect.NewMediaAppServiceClient(w.http, w.base)
}

func (w *world) sellerProcurement() procurementv1alpha1connect.SellerProcurementAppServiceClient {
	return procurementv1alpha1connect.NewSellerProcurementAppServiceClient(w.http, w.base)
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

func (w *world) leafCategory(t *testing.T) uuid.UUID {
	t.Helper()
	return parsed(t, w.text(t, "SELECT id::text FROM catalog.categories WHERE parent_id IS NOT NULL ORDER BY id LIMIT 1"))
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
