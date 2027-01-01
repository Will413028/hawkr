//go:build integration

package refusal_test

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	moneypb "google.golang.org/genproto/googleapis/type/money"
)

const catalogApp = "catalog.v1alpha1.SellerCatalogAppService"

type goods struct {
	owner     actor
	title     string
	product   catalog.Product
	productID string
	sku       string
	etag      string
	asset     string
	objectKey string
}

func (w *world) goods(t *testing.T) goods {
	t.Helper()
	a := w.merchant(t)
	title := "商品" + nonce()
	token := w.uploads.Public(t, media.Uploader{AccountID: a.account}, "goods-"+nonce()).Token
	p, err := w.stack.Catalog.CreateProduct(context.Background(), a.store, media.Uploader{AccountID: a.account}, catalog.ProductInput{
		Title: title, CategoryID: w.leafCategory(t), Skus: []catalog.SkuInput{{Price: 100, Currency: "TWD", StockQty: 10}},
		Gallery: []catalog.Image{{Token: token}},
	}, nil)
	p = must(t, p, err)
	return goods{
		owner: a, title: title, product: p, productID: p.ID.String(), sku: p.Skus[0].ID.String(), etag: catalog.Etag(p.Version),
		asset: p.Gallery[0].AssetID.String(), objectKey: w.text(t, "SELECT object_key FROM catalog.product_images WHERE product_id = $1", p.ID.String()),
	}
}

func (w *world) goodsOf(a actor) func(*testing.T) string {
	mine := "(SELECT id FROM catalog.products WHERE store_id = $1)"
	return w.snapshot(
		from("catalog.products WHERE store_id = $1", a.store),
		from("catalog.product_skus WHERE product_id IN "+mine, a.store),
		from("catalog.product_images WHERE product_id IN "+mine, a.store),
		from("media.staged_uploads WHERE uploader_account_id = $1", a.account),
	)
}

func productInput(category string, gallery []*pb.ImageInput) *pb.ProductInput {
	return &pb.ProductInput{
		Title: "帆布袋" + nonce(), CategoryId: category, Gallery: gallery,
		Skus: []*pb.SkuInput{{Price: &moneypb.Money{CurrencyCode: "TWD", Units: 100}, InitialStock: 3}},
	}
}

func stagedImageInput(token string) *pb.ImageInput {
	return &pb.ImageInput{Source: &pb.ImageInput_StagedToken{StagedToken: token}}
}

func assetImageInput(asset string) *pb.ImageInput {
	return &pb.ImageInput{Source: &pb.ImageInput_AssetId{AssetId: asset}}
}

func imageBlock(in *pb.ImageInput) []*pb.DescriptionBlock {
	return []*pb.DescriptionBlock{{Block: &pb.DescriptionBlock_Image{Image: in}}}
}

type productField struct {
	put func(in *pb.ProductInput, value string)
}

func (w *world) profileOf(t *testing.T, a actor) string {
	t.Helper()
	return w.text(t, "SELECT profile_id::text FROM shipping.shipping_profiles WHERE store_id = $1 ORDER BY profile_id LIMIT 1", a.store)
}

func (w *world) productFields(t *testing.T) map[string]productField {
	t.Helper()
	return map[string]productField{
		"product.gallery.asset_id": {
			put: func(in *pb.ProductInput, v string) { in.Gallery = []*pb.ImageInput{assetImageInput(v)} },
		},
		"product.gallery.staged_token": {
			put: func(in *pb.ProductInput, v string) { in.Gallery = []*pb.ImageInput{stagedImageInput(v)} },
		},
		"product.description.image.asset_id": {
			put: func(in *pb.ProductInput, v string) { in.Gallery, in.Description = nil, imageBlock(assetImageInput(v)) },
		},
		"product.description.image.staged_token": {
			put: func(in *pb.ProductInput, v string) { in.Description = imageBlock(stagedImageInput(v)) },
		},
		"product.shipping_profile_id": {
			put: func(in *pb.ProductInput, v string) { in.ShippingProfileId = &v },
		},
	}
}

func (w *world) ownInput(t *testing.T, a actor, category string) *pb.ProductInput {
	t.Helper()
	token := w.uploads.Public(t, media.Uploader{AccountID: a.account}, "own-"+nonce()).Token
	return productInput(category, []*pb.ImageInput{stagedImageInput(token)})
}

func (w *world) productTarget(t *testing.T, field string, a goods) (target, absent string) {
	t.Helper()
	switch field {
	case "product.shipping_profile_id":
		return w.profileOf(t, a.owner), newUUID()
	case "product.gallery.asset_id", "product.description.image.asset_id":
		return a.asset, newUUID()
	default:
		token := w.uploads.Public(t, media.Uploader{AccountID: a.owner.account}, "offered-"+nonce()).Token
		return token, unknownToken(token)
	}
}

func createProductCase(field string) caseSetup {
	return func(t *testing.T, w *world) probe {
		a, b := w.goods(t), w.merchant(t)
		category := w.leafCategory(t).String()
		f := w.productFields(t)[field]
		target, absent := w.productTarget(t, field, a)
		create := func(who actor, in *pb.ProductInput, v string) (proto.Message, error) {
			f.put(in, v)
			return reply(w.catalogApp().CreateProduct(context.Background(), as(who, &pb.CreateProductRequest{Product: in, RequestId: newUUID()})))
		}
		return probe{
			target: target, absent: absent,
			as: func(t *testing.T, sent string) (proto.Message, error) {
				return create(b, w.ownInput(t, b, category), sent)
			},
			owner: func(t *testing.T) {
				_, err := create(a.owner, w.ownInput(t, a.owner, category), target)
				ownerOK(t, err)
			},
			snapshot: w.goodsOf(a.owner),
			secrets:  []string{a.title, a.objectKey},
		}
	}
}

func updateProductCase(field string) caseSetup {
	return func(t *testing.T, w *world) probe {
		a, b := w.goods(t), w.goods(t)
		category := w.leafCategory(t).String()
		f := w.productFields(t)[field]
		target, absent := w.productTarget(t, field, a)
		update := func(who actor, g goods, v string) (proto.Message, error) {
			in := productInput(category, []*pb.ImageInput{assetImageInput(g.asset)})
			f.put(in, v)
			return reply(w.catalogApp().UpdateProduct(context.Background(), as(who, &pb.UpdateProductRequest{
				ProductId: g.productID, Product: in, Etag: g.etag, RequestId: newUUID(),
			})))
		}
		return probe{
			target: target, absent: absent,
			as: func(_ *testing.T, sent string) (proto.Message, error) { return update(b.owner, b, sent) },
			owner: func(t *testing.T) {
				_, err := update(a.owner, a, target)
				ownerOK(t, err)
			},
			snapshot: w.goodsOf(a.owner),
			secrets:  []string{a.title, a.objectKey},
		}
	}
}

func productCase(of func(goods) string, call func(w *world, who actor, id string, g goods) (proto.Message, error)) caseSetup {
	return func(t *testing.T, w *world) probe {
		a, b := w.goods(t), w.merchant(t)
		return probe{
			target: of(a), absent: newUUID(),
			as: func(_ *testing.T, sent string) (proto.Message, error) { return call(w, b, sent, a) },
			owner: func(t *testing.T) {
				_, err := call(w, a.owner, of(a), a)
				ownerOK(t, err)
			},
			snapshot: w.goodsOf(a.owner),
			secrets:  []string{a.title, a.objectKey},
		}
	}
}

func catalogCases() map[string]caseSetup {
	ctx := context.Background()
	productID := func(g goods) string { return g.productID }
	sku := func(g goods) string { return g.sku }
	cases := map[string]caseSetup{
		key(catalogApp, "GetMyProduct", "product_id"): productCase(productID, func(w *world, who actor, id string, _ goods) (proto.Message, error) {
			return reply(w.catalogApp().GetMyProduct(ctx, as(who, &pb.GetMyProductRequest{ProductId: id})))
		}),
		key(catalogApp, "DeleteProduct", "product_id"): productCase(productID, func(w *world, who actor, id string, g goods) (proto.Message, error) {
			return reply(w.catalogApp().DeleteProduct(ctx, as(who, &pb.DeleteProductRequest{ProductId: id, Etag: g.etag, RequestId: newUUID()})))
		}),
		key(catalogApp, "SetProductStatus", "product_id"): productCase(productID, func(w *world, who actor, id string, g goods) (proto.Message, error) {
			return reply(w.catalogApp().SetProductStatus(ctx, as(who, &pb.SetProductStatusRequest{
				ProductId: id, Status: pb.ProductStatus_PRODUCT_STATUS_ACTIVE, Etag: g.etag, RequestId: newUUID(),
			})))
		}),
		key(catalogApp, "AdjustStock", "sku_id"): productCase(sku, func(w *world, who actor, id string, _ goods) (proto.Message, error) {
			return reply(w.catalogApp().AdjustStock(ctx, as(who, &pb.AdjustStockRequest{SkuId: id, Delta: 1, RequestId: newUUID()})))
		}),
		key(catalogApp, "SetStock", "sku_id"): productCase(sku, func(w *world, who actor, id string, _ goods) (proto.Message, error) {
			return reply(w.catalogApp().SetStock(ctx, as(who, &pb.SetStockRequest{SkuId: id, Quantity: 5, ExpectedQuantity: 10, RequestId: newUUID()})))
		}),
		key(catalogApp, "BatchArchiveProducts", "items.product_id"): func(t *testing.T, w *world) probe {
			a, b := w.goods(t), w.merchant(t)
			active, err := w.stack.Catalog.SetProductStatus(ctx, a.owner.store, a.product.ID, a.product.Version, catalog.StatusActive, nil)
			active = must(t, active, err)
			etag := catalog.Etag(active.Version)
			archive := func(who actor, id string) (proto.Message, error) {
				return reply(w.catalogApp().BatchArchiveProducts(ctx, as(who, &pb.BatchArchiveProductsRequest{
					Items: []*pb.BatchArchiveItem{{ProductId: id, Etag: etag}}, RequestId: newUUID(),
				})))
			}
			return probe{
				target: a.productID, absent: newUUID(),
				as: func(_ *testing.T, sent string) (proto.Message, error) { return archive(b, sent) },
				owner: func(t *testing.T) {
					_, err := archive(a.owner, a.productID)
					ownerOK(t, err)
				},
				snapshot: w.goodsOf(a.owner),
				secrets:  []string{a.title, a.objectKey},
			}
		},
		key(catalogApp, "UpdateProduct", "product_id"): func(t *testing.T, w *world) probe {
			a, b := w.goods(t), w.goods(t)
			category := w.leafCategory(t).String()
			update := func(who actor, id, etag, asset string) (proto.Message, error) {
				return reply(w.catalogApp().UpdateProduct(ctx, as(who, &pb.UpdateProductRequest{
					ProductId: id, Product: productInput(category, []*pb.ImageInput{assetImageInput(asset)}), Etag: etag, RequestId: newUUID(),
				})))
			}
			return probe{
				target: a.productID, absent: newUUID(),
				as: func(_ *testing.T, sent string) (proto.Message, error) { return update(b.owner, sent, b.etag, b.asset) },
				owner: func(t *testing.T) {
					_, err := update(a.owner, a.productID, a.etag, a.asset)
					ownerOK(t, err)
				},
				snapshot: w.goodsOf(a.owner),
				secrets:  []string{a.title, a.objectKey},
			}
		},
	}
	for _, field := range []string{
		"product.gallery.asset_id", "product.gallery.staged_token", "product.description.image.asset_id",
		"product.description.image.staged_token", "product.shipping_profile_id",
	} {
		if !strings.HasSuffix(field, ".asset_id") {
			cases[key(catalogApp, "CreateProduct", field)] = createProductCase(field)
		}
		cases[key(catalogApp, "UpdateProduct", field)] = updateProductCase(field)
	}
	return cases
}
