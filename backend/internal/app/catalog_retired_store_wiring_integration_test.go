//go:build integration

package app

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func TestCreateProductUnderRetiredStoreIsRejectedByWiredModules(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	ctx := context.Background()
	storeID, accountID := f.store()
	if _, err := sellerfixture.Close(ctx, f.d, f.seller, accountID); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(retention.Period(retention.StoreClosure) + time.Second)
	if _, err := f.seller.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	cats, err := f.catalog.Categories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var leaf = cats[0].ID
	for _, c := range cats {
		if c.IsLeaf() {
			leaf = c.ID
			break
		}
	}
	_, err = f.catalog.CreateProduct(ctx, storeID, media.Uploader{AccountID: accountID}, catalog.ProductInput{
		Title: "退場後", CategoryID: leaf, Gallery: []catalog.Image{{Token: "retired-img"}}, Skus: []catalog.SkuInput{{Currency: "TWD", Price: 120, StockQty: 1}},
	}, nil)
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("create under a retired store: %v, want NotFound", err)
	}
	var n int
	if err := f.d.Pool().QueryRow(ctx, `SELECT count(*) FROM catalog.products WHERE store_id = $1`, storeID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("retired store holds %d products (err=%v)", n, err)
	}
}
