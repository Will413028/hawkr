package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1/catalogv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
)

type App struct {
	m      SellerModule
	stores ActingStores
	runner httpdelegation.Runner
	idem   rpc.IdempotencyStore
	images rpc.Images
	log    *slog.Logger
	table  map[string]declaration
}

var _ catalogv1alpha1connect.SellerCatalogAppServiceHandler = (*App)(nil)

const maxDelegatedPageSize = 50

func NewApp(m SellerModule, stores ActingStores, runner httpdelegation.Runner, idem rpc.IdempotencyStore, images rpc.Images, log *slog.Logger) (*App, error) {
	return newApp(declarations, m, stores, runner, idem, images, log)
}

func newApp(table map[string]declaration, m SellerModule, stores ActingStores, runner httpdelegation.Runner, idem rpc.IdempotencyStore, images rpc.Images, log *slog.Logger) (*App, error) {
	switch {
	case log == nil:
		return nil, fmt.Errorf("httpapi/catalog：需要 logger")
	case m == nil:
		return nil, fmt.Errorf("httpapi/catalog：需要 catalog 模組")
	case stores == nil:
		return nil, fmt.Errorf("httpapi/catalog：需要賣家的店家來源")
	case runner == nil:
		return nil, fmt.Errorf("httpapi/catalog：代行需要 delegation")
	case idem == nil:
		return nil, fmt.Errorf("httpapi/catalog：寫入需要冪等元件")
	}
	if err := checkDeclarations(table, serviceDescriptor()); err != nil {
		return nil, err
	}
	return &App{m: m, stores: stores, runner: runner, idem: idem, images: images, log: log, table: table}, nil
}

type scope struct {
	storeID  int64
	uploader media.Uploader
	actor    *delegatedactor.Actor
}

func delegatedCaller(ctx context.Context) (moddelegation.DelegatedCaller, bool) {
	c, err := httpdelegation.CallerFrom(ctx)
	return c, err == nil
}

func (h *App) owner(ctx context.Context, procedure string) (scope, error) {
	d, ok := h.table[procedure]
	if !ok || d.capability == "" {
		return scope{}, fmt.Errorf("httpapi/catalog：%s 沒有宣告賣家能力", procedure)
	}
	p, err := rpc.RequireAccount(ctx)
	if err != nil {
		return scope{}, err
	}
	st, err := h.stores.ActingStore(ctx, p.ID, d.capability)
	if err != nil {
		return scope{}, err
	}
	return scope{storeID: st.StoreID, uploader: media.Uploader{ID: p.ID}}, nil
}

func delegatedScope(c moddelegation.DelegatedCaller, st seller.Store, actor *delegatedactor.Actor) scope {
	return scope{storeID: st.StoreID, uploader: media.Uploader{ID: c.Session.Actor.AdminID, Admin: true, Store: st.StoreID}, actor: actor}
}

func (h *App) read(ctx context.Context, procedure string, fn func(ctx context.Context, s scope) error) error {
	if c, ok := delegatedCaller(ctx); ok {
		return h.runner.DelegatedRead(ctx, c, func(ctx context.Context, st seller.Store) error {
			return fn(ctx, delegatedScope(c, st, nil))
		})
	}
	s, err := h.owner(ctx, procedure)
	if err != nil {
		return err
	}
	return fn(ctx, s)
}

type writeCall struct {
	procedure string
	method    *moddelegation.DelegatedMethod
	audit     moddelegation.DelegatedWrite
	request   proto.Message
}

func idempotentWrite[Resp proto.Message](ctx context.Context, h *App, wc writeCall, newResp func() Resp, resourceOf func(Resp) string, fn func(ctx context.Context, s scope) (Resp, error)) (Resp, error) {
	if c, ok := delegatedCaller(ctx); ok {
		if wc.method != nil {
			c.Method = *wc.method
		}
		return httpdelegation.IdempotentWrite(ctx, h.runner, h.idem, h.log, c,
			httpdelegation.Write[Resp]{Procedure: wc.procedure, Request: wc.request, Audit: wc.audit, New: newResp, ResourceOf: resourceOf},
			func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (Resp, error) {
				return fn(ctx, delegatedScope(c, st, actor))
			},
			func(_ context.Context, out Resp, _ moddelegation.DelegatedWriteResult) (Resp, error) { return out, nil })
	}
	var zero Resp
	hash, err := rpc.RequestHash(wc.request)
	if err != nil {
		return zero, err
	}
	owner, err := h.owner(ctx, wc.procedure)
	if err != nil {
		return zero, err
	}
	key := idempotency.Key{StoreID: owner.storeID, Method: wc.procedure, RequestID: wc.audit.RequestID}
	out, _, err := rpc.Idempotent(ctx, h.idem, key, hash, newResp, func(ctx context.Context) (Resp, error) { return fn(ctx, owner) })
	return out, err
}

func noResource[Resp any](Resp) string { return "" }

func sellerFilter(in *pb.MyProductFilter) (catalog.SellerFilter, error) {
	query := normalizeQuery(in.GetQuery())
	if err := tooLong("filter.query", query, maxMyQueryRunes); err != nil {
		return catalog.SellerFilter{}, err
	}
	return catalog.SellerFilter{
		Status:      rpc.EnumFromProto[catalog.ProductStatus](in.GetStatus()),
		StockStatus: rpc.EnumFromProto[catalog.StockStatus](in.GetStockStatus()),
		Query:       query,
	}, nil
}

func (h *App) ListMyProducts(ctx context.Context, req *connect.Request[pb.ListMyProductsRequest]) (*connect.Response[pb.ListMyProductsResponse], error) {
	msg := req.Msg
	if err := checkPageSize(msg.GetPageSize()); err != nil {
		return nil, err
	}
	f, err := sellerFilter(msg.GetFilter())
	if err != nil {
		return nil, err
	}
	size := msg.GetPageSize()
	if _, ok := delegatedCaller(ctx); ok && (size <= 0 || size > maxDelegatedPageSize) {
		size = maxDelegatedPageSize
	}
	out := &pb.ListMyProductsResponse{}
	err = h.read(ctx, catalogv1alpha1connect.SellerCatalogAppServiceListMyProductsProcedure, func(ctx context.Context, s scope) error {
		sc := rpc.FilterScope(catalogv1alpha1connect.SellerCatalogAppServiceListMyProductsProcedure, rpc.FormatID(s.storeID), string(f.Status), string(f.StockStatus), f.Query)
		after, err := decodeCursor(sc, msg.GetPageToken())
		if err != nil {
			return err
		}
		page, err := h.m.ListSellerProducts(ctx, s.storeID, f, after, size)
		if err != nil {
			return failure(ctx, err, sellerListPaths)
		}
		if out.Products, err = sellerSummaries(h.images, page.Items); err != nil {
			return err
		}
		out.NextPageToken = nextToken(sc, page.Next)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) GetMyProduct(ctx context.Context, req *connect.Request[pb.GetMyProductRequest]) (*connect.Response[pb.GetMyProductResponse], error) {
	id, err := rpc.ParseUUID("product_id", req.Msg.GetProductId())
	if err != nil {
		return nil, err
	}
	out := &pb.GetMyProductResponse{}
	err = h.read(ctx, catalogv1alpha1connect.SellerCatalogAppServiceGetMyProductProcedure, func(ctx context.Context, s scope) error {
		p, err := h.m.Product(ctx, s.storeID, id)
		if err != nil {
			return failure(ctx, err, noPaths)
		}
		out.Product, err = sellerProduct(h.images, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) CountMyProducts(ctx context.Context, req *connect.Request[pb.CountMyProductsRequest]) (*connect.Response[pb.CountMyProductsResponse], error) {
	f, err := sellerFilter(req.Msg.GetFilter())
	if err != nil {
		return nil, err
	}
	out := &pb.CountMyProductsResponse{DefaultLowStockThreshold: catalog.DefaultLowStockThreshold}
	err = h.read(ctx, catalogv1alpha1connect.SellerCatalogAppServiceCountMyProductsProcedure, func(ctx context.Context, s scope) error {
		n, err := h.m.CountSellerProducts(ctx, s.storeID, f)
		if err != nil {
			return failure(ctx, err, sellerListPaths)
		}
		out.Count = n
		return nil
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func deterministic(m proto.Message) ([]byte, error) {
	return proto.MarshalOptions{Deterministic: true}.Marshal(m)
}

func (h *App) CreateProduct(ctx context.Context, req *connect.Request[pb.CreateProductRequest]) (*connect.Response[pb.CreateProductResponse], error) {
	msg := req.Msg
	if msg.GetProduct() == nil {
		return nil, rpc.RequiredField("product", "product 必填")
	}
	rid, err := requestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	in, err := toInput(msg.GetProduct())
	if err != nil {
		return nil, err
	}
	raw, err := deterministic(msg.GetProduct())
	if err != nil {
		return nil, err
	}
	out, err := idempotentWrite(ctx, h, writeCall{
		procedure: catalogv1alpha1connect.SellerCatalogAppServiceCreateProductProcedure, request: msg,
		audit: moddelegation.DelegatedWrite{
			RequestID: rid, ResourceName: moddelegation.AuditName(in.Title),
			PayloadHash: moddelegation.DelegatedPayloadHash(moddelegation.AuditProductCreate, raw),
		},
	}, func() *pb.CreateProductResponse { return &pb.CreateProductResponse{} },
		func(r *pb.CreateProductResponse) string { return r.GetProduct().GetId() },
		func(ctx context.Context, s scope) (*pb.CreateProductResponse, error) {
			p, err := h.m.CreateProduct(ctx, s.storeID, s.uploader, rid, in, s.actor)
			if err != nil {
				return nil, failure(ctx, err, createPaths)
			}
			sp, err := sellerProduct(h.images, p)
			return &pb.CreateProductResponse{Product: sp}, err
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) UpdateProduct(ctx context.Context, req *connect.Request[pb.UpdateProductRequest]) (*connect.Response[pb.UpdateProductResponse], error) {
	msg := req.Msg
	id, err := rpc.ParseUUID("product_id", msg.GetProductId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	rid, err := requestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	if msg.GetProduct() == nil {
		return nil, rpc.RequiredField("product", "product 必填")
	}
	in, err := toInput(msg.GetProduct())
	if err != nil {
		return nil, err
	}
	raw, err := deterministic(msg.GetProduct())
	if err != nil {
		return nil, err
	}
	out, err := idempotentWrite(ctx, h, writeCall{
		procedure: catalogv1alpha1connect.SellerCatalogAppServiceUpdateProductProcedure, request: msg,
		audit: moddelegation.DelegatedWrite{
			RequestID: rid, ResourceID: id.String(), Version: &version,
			PayloadHash: moddelegation.DelegatedPayloadHash(moddelegation.AuditProductUpdate, id, version, raw),
		},
	}, func() *pb.UpdateProductResponse { return &pb.UpdateProductResponse{} }, noResource[*pb.UpdateProductResponse],
		func(ctx context.Context, s scope) (*pb.UpdateProductResponse, error) {
			p, err := h.m.UpdateProduct(ctx, s.storeID, s.uploader, id, version, in, s.actor)
			if err != nil {
				return nil, failure(ctx, err, updatePaths)
			}
			sp, err := sellerProduct(h.images, p)
			return &pb.UpdateProductResponse{Product: sp}, err
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) SetProductStatus(ctx context.Context, req *connect.Request[pb.SetProductStatusRequest]) (*connect.Response[pb.SetProductStatusResponse], error) {
	msg := req.Msg
	id, err := rpc.ParseUUID("product_id", msg.GetProductId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	rid, err := requestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	to := rpc.EnumFromProto[catalog.ProductStatus](msg.GetStatus())
	method, ok := statusMethods[to]
	if !ok {
		return nil, fieldError("status", "status 必填")
	}
	out, err := idempotentWrite(ctx, h, writeCall{
		procedure: catalogv1alpha1connect.SellerCatalogAppServiceSetProductStatusProcedure, method: &method, request: msg,
		audit: moddelegation.DelegatedWrite{
			RequestID: rid, ResourceID: id.String(), Version: &version,
			PayloadHash: moddelegation.DelegatedPayloadHash(method.Action, id, version),
		},
	}, func() *pb.SetProductStatusResponse { return &pb.SetProductStatusResponse{} }, noResource[*pb.SetProductStatusResponse],
		func(ctx context.Context, s scope) (*pb.SetProductStatusResponse, error) {
			p, err := h.m.SetProductStatus(ctx, s.storeID, id, version, to, s.actor)
			if err != nil {
				out := failure(ctx, err, statusPaths)
				var ae *apperr.Error
				if errors.Is(err, catalog.ErrNotPublished) && errors.As(out, &ae) {
					_ = ae.WithMetadata("notPublishedProductIds", id.String())
				}
				return nil, out
			}
			sp, err := sellerProduct(h.images, p)
			return &pb.SetProductStatusResponse{Product: sp}, err
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) DeleteProduct(ctx context.Context, req *connect.Request[pb.DeleteProductRequest]) (*connect.Response[pb.DeleteProductResponse], error) {
	msg := req.Msg
	id, err := rpc.ParseUUID("product_id", msg.GetProductId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.VersionFromEtag(msg.GetEtag())
	if err != nil {
		return nil, err
	}
	rid, err := requestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	w := moddelegation.DelegatedWrite{RequestID: rid, ResourceID: id.String(), PayloadHash: moddelegation.DelegatedPayloadHash(moddelegation.AuditProductDelete, id, version)}
	if version != 0 {
		w.Version = &version
	}
	out, err := idempotentWrite(ctx, h, writeCall{procedure: catalogv1alpha1connect.SellerCatalogAppServiceDeleteProductProcedure, request: msg, audit: w},
		func() *pb.DeleteProductResponse { return &pb.DeleteProductResponse{} }, noResource[*pb.DeleteProductResponse],
		func(ctx context.Context, s scope) (*pb.DeleteProductResponse, error) {
			if err := h.m.DeleteProduct(ctx, s.storeID, id, version, s.actor); err != nil {
				return nil, failure(ctx, err, deletePaths)
			}
			return &pb.DeleteProductResponse{}, nil
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) AdjustStock(ctx context.Context, req *connect.Request[pb.AdjustStockRequest]) (*connect.Response[pb.AdjustStockResponse], error) {
	msg := req.Msg
	sku, err := rpc.ParseUUID("sku_id", msg.GetSkuId())
	if err != nil {
		return nil, err
	}
	rid, err := requestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	if msg.GetDelta() == 0 {
		return nil, fieldError("delta", "調整的數量不得為 0")
	}
	out, err := idempotentWrite(ctx, h, writeCall{
		procedure: catalogv1alpha1connect.SellerCatalogAppServiceAdjustStockProcedure, request: msg,
		audit: moddelegation.DelegatedWrite{
			RequestID: rid, PayloadHash: moddelegation.DelegatedPayloadHash(moddelegation.AuditProductStockAdjust, sku, msg.GetDelta()),
		},
	}, func() *pb.AdjustStockResponse { return &pb.AdjustStockResponse{} }, noResource[*pb.AdjustStockResponse],
		func(ctx context.Context, s scope) (*pb.AdjustStockResponse, error) {
			if err := h.m.AdjustStock(ctx, s.storeID, rid.String(), sku, msg.GetDelta(), s.actor); err != nil {
				return nil, failure(ctx, err, adjustPaths)
			}
			st, err := h.stockResult(ctx, s.storeID, sku)
			return &pb.AdjustStockResponse{Sku: st}, err
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) SetStock(ctx context.Context, req *connect.Request[pb.SetStockRequest]) (*connect.Response[pb.SetStockResponse], error) {
	msg := req.Msg
	sku, err := rpc.ParseUUID("sku_id", msg.GetSkuId())
	if err != nil {
		return nil, err
	}
	rid, err := requestID(msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	if msg.GetQuantity() < 0 {
		return nil, fieldError("quantity", "庫存不得為負數")
	}
	if msg.GetExpectedQuantity() < 0 {
		return nil, fieldError("expected_quantity", "預期的庫存不得為負數")
	}
	out, err := idempotentWrite(ctx, h, writeCall{
		procedure: catalogv1alpha1connect.SellerCatalogAppServiceSetStockProcedure, request: msg,
		audit: moddelegation.DelegatedWrite{
			RequestID: rid, PayloadHash: moddelegation.DelegatedPayloadHash(moddelegation.AuditProductStockSet, sku, msg.GetQuantity(), msg.GetExpectedQuantity()),
		},
	}, func() *pb.SetStockResponse { return &pb.SetStockResponse{} }, noResource[*pb.SetStockResponse],
		func(ctx context.Context, s scope) (*pb.SetStockResponse, error) {
			if err := h.m.SetStock(ctx, s.storeID, rid.String(), sku, msg.GetQuantity(), msg.GetExpectedQuantity(), s.actor); err != nil {
				return nil, failure(ctx, err, setPaths)
			}
			st, err := h.stockResult(ctx, s.storeID, sku)
			return &pb.SetStockResponse{Sku: st}, err
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) stockResult(ctx context.Context, storeID int64, sku uuid.UUID) (*pb.Sku, error) {
	st, err := h.m.OwnSku(ctx, storeID, sku)
	if err != nil {
		return nil, failure(ctx, err, noPaths)
	}
	return sellerSku(st), nil
}

func batchItems(in []*pb.BatchArchiveItem) ([]catalog.VersionedProduct, error) {
	if len(in) == 0 || len(in) > moddelegation.DelegationMaxBatch {
		return nil, rpc.RequiredField("items", fmt.Sprintf("items 必須是 1 到 %d 項", moddelegation.DelegationMaxBatch))
	}
	out := make([]catalog.VersionedProduct, len(in))
	seen := make(map[uuid.UUID]bool, len(in))
	for i, it := range in {
		id, err := rpc.ParseUUID(fmt.Sprintf("items[%d].product_id", i), it.GetProductId())
		if err != nil {
			return nil, err
		}
		if seen[id] {
			return nil, rpc.RequiredField(fmt.Sprintf("items[%d].product_id", i), "items 的商品不得重複")
		}
		seen[id] = true
		version, err := rpc.RequiredVersionField(it.GetEtag(), fmt.Sprintf("items[%d].etag", i))
		if err != nil {
			return nil, err
		}
		out[i] = catalog.VersionedProduct{ProductID: id, Version: version}
	}
	return out, nil
}

func (h *App) BatchArchiveProducts(ctx context.Context, req *connect.Request[pb.BatchArchiveProductsRequest]) (*connect.Response[pb.BatchArchiveProductsResponse], error) {
	rid, err := requestID(req.Msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	items, err := batchItems(req.Msg.GetItems())
	if err != nil {
		return nil, err
	}
	sorted := slices.Clone(items)
	slices.SortFunc(sorted, func(a, b catalog.VersionedProduct) int { return a.ProductID.Compare(b.ProductID) })
	out, err := idempotentWrite(ctx, h, writeCall{
		procedure: catalogv1alpha1connect.SellerCatalogAppServiceBatchArchiveProductsProcedure, request: req.Msg,
		audit: moddelegation.DelegatedWrite{
			RequestID: rid, ResourceName: moddelegation.BatchResourceName(len(items)),
			PayloadHash: moddelegation.DelegatedPayloadHash(moddelegation.AuditProductBatchUnpublish, sorted),
		},
	}, func() *pb.BatchArchiveProductsResponse { return &pb.BatchArchiveProductsResponse{} }, noResource[*pb.BatchArchiveProductsResponse],
		func(ctx context.Context, s scope) (*pb.BatchArchiveProductsResponse, error) {
			done, err := h.m.UnpublishProducts(ctx, s.storeID, items, s.actor)
			if err != nil {
				return nil, failure(ctx, err, batchPaths)
			}
			return archivedProducts(items, done)
		})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func archivedProducts(items []catalog.VersionedProduct, done []catalog.UnpublishedItem) (*pb.BatchArchiveProductsResponse, error) {
	after := make(map[uuid.UUID]int64, len(done))
	for _, it := range done {
		after[it.ProductID] = it.VersionAfter
	}
	out := &pb.BatchArchiveProductsResponse{Products: make([]*pb.ArchivedProduct, len(items))}
	for i, it := range items {
		v, ok := after[it.ProductID]
		if !ok {
			return nil, fmt.Errorf("httpapi/catalog：批次下架的結果沒有商品 %s", it.ProductID)
		}
		out.Products[i] = &pb.ArchivedProduct{
			ProductId: it.ProductID.String(), Etag: catalog.Etag(v), Status: rpc.EnumToProto[pb.ProductStatus](catalog.StatusArchived),
		}
	}
	return out, nil
}
