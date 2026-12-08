package catalogserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"uuid"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/legacy/gen/product"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/product/productconnect"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
)

const (
	codeOK           = 0
	codeInvalidParam = 400
	codeNotFound     = 404

	statusSuccess           = "SUCCESS"
	statusInsufficientStock = "INSUFFICIENT_STOCK"
	statusNoopNotFound      = "NOOP_NOT_FOUND"
	statusSystemError       = "SYSTEM_ERROR"

	maxCheckoutSkus = 100
	maxCartSkus     = 200
)

func RestoreKey(stockTxID string) string { return "restore:" + stockTxID }

type Catalog interface {
	DeductStock(ctx context.Context, key string, items []catalog.StockItem) error
	RestoreStock(ctx context.Context, key, deductKey string, items []catalog.StockItem) error
	CheckoutSnapshot(ctx context.Context, skuIDs []uuid.UUID) (map[uuid.UUID]catalog.SkuSnapshot, error)
	SkuCartInfo(ctx context.Context, skuIDs []uuid.UUID) (map[uuid.UUID]catalog.SkuSnapshot, error)
}

type Server struct {
	productconnect.UnimplementedProductServiceHandler
	catalog Catalog
	log     *slog.Logger
}

var _ productconnect.ProductServiceHandler = (*Server)(nil)

func New(c Catalog, log *slog.Logger) *Server {
	if c == nil {
		panic("catalogserver: missing dependency")
	}
	if log == nil {
		log = slog.Default()
	}
	return &Server{catalog: c, log: log}
}

func stockResponse(status, msg string, insufficient ...*pb.InsufficientItem) *connect.Response[pb.StockOperationResponse] {
	return connect.NewResponse(&pb.StockOperationResponse{Status: status, Message: msg, InsufficientItems: insufficient})
}

func parseItems(in []*pb.StockItem) ([]catalog.StockItem, string) {
	out := make([]catalog.StockItem, 0, len(in))
	for _, it := range in {
		id, err := uuid.Parse(it.GetSkuId())
		if err != nil || id == uuid.Nil() {
			return nil, fmt.Sprintf("sku_id %q 不是 UUID", it.GetSkuId())
		}
		q, err := strconv.ParseInt(it.GetQuantity(), 10, 32)
		if err != nil || q <= 0 {
			return nil, fmt.Sprintf("quantity %q 不是正整數", it.GetQuantity())
		}
		out = append(out, catalog.StockItem{SkuID: id, Quantity: int32(q)})
	}
	return out, ""
}

func checkStockRequest(txID string, items []*pb.StockItem) *connect.Response[pb.StockOperationResponse] {
	switch {
	case txID == "":
		return stockResponse(statusSystemError, "stock_tx_id 為必填欄位")
	case len(items) == 0:
		return stockResponse(statusSystemError, "items 不可為空")
	}
	return nil
}

func (s *Server) DeductStock(ctx context.Context, req *connect.Request[pb.DeductStockRequest]) (*connect.Response[pb.StockOperationResponse], error) {
	m := req.Msg
	if invalid := checkStockRequest(m.GetStockTxId(), m.GetItems()); invalid != nil {
		return invalid, nil
	}
	items, bad := parseItems(m.GetItems())
	if bad != "" {
		return stockResponse(statusSystemError, "參數格式錯誤: "+bad), nil
	}
	err := s.catalog.DeductStock(ctx, m.GetStockTxId(), items)
	var short *catalog.InsufficientStockError
	switch {
	case err == nil:
		return stockResponse(statusSuccess, "庫存扣減成功"), nil
	case errors.As(err, &short):
		return s.insufficient(ctx, err, items, false, func(it catalog.StockItem, _ catalog.SkuSnapshot, _ bool) bool { return it.SkuID == short.SkuID }), nil
	case errors.Is(err, catalog.ErrSkuNotFound):
		return s.insufficient(ctx, err, items, false, func(_ catalog.StockItem, snap catalog.SkuSnapshot, found bool) bool { return !found || snap.Deleted }), nil
	case errors.Is(err, catalog.ErrProductNotPurchasable):
		return s.insufficient(ctx, err, items, true, func(_ catalog.StockItem, snap catalog.SkuSnapshot, found bool) bool {
			return found && !snap.Deleted && !snap.Active
		}), nil
	case errors.Is(err, catalog.ErrInvalidStockInput), errors.Is(err, catalog.ErrIdempotencyKeyReused):
		s.log.Warn("catalogserver：DeductStock 請求不合法", "stock_tx_id", m.GetStockTxId(), "err", err)
		return stockResponse(statusSystemError, "參數格式錯誤: "+err.Error()), nil
	default:
		s.log.Error("catalogserver：DeductStock 失敗", "stock_tx_id", m.GetStockTxId(), "err", err)
		return stockResponse(statusSystemError, "系統錯誤"), nil
	}
}

func (s *Server) insufficient(ctx context.Context, cause error, items []catalog.StockItem, unavailable bool, match func(catalog.StockItem, catalog.SkuSnapshot, bool) bool) *connect.Response[pb.StockOperationResponse] {
	ids := make([]uuid.UUID, len(items))
	for i, it := range items {
		ids[i] = it.SkuID
	}
	snaps, err := s.catalog.SkuCartInfo(ctx, ids)
	if err != nil {
		s.log.Warn("catalogserver：讀取不足明細的現有庫存失敗，available 以 0 回報", "err", err)
		snaps = nil
	}
	var out []*pb.InsufficientItem
	for _, it := range items {
		snap, found := snaps[it.SkuID]
		if !match(it, snap, found) {
			continue
		}
		available := int32(0)
		if found && !snap.Deleted && !unavailable {
			available = snap.StockQty
		}
		out = append(out, &pb.InsufficientItem{SkuId: it.SkuID.String(), RequestedQty: strconv.Itoa(int(it.Quantity)), AvailableQty: strconv.Itoa(int(available))})
	}
	if len(out) == 0 {
		return stockResponse(statusSystemError, cause.Error())
	}
	return stockResponse(statusInsufficientStock, cause.Error(), out...)
}

func (s *Server) RestoreStock(ctx context.Context, req *connect.Request[pb.RestoreStockRequest]) (*connect.Response[pb.StockOperationResponse], error) {
	m := req.Msg
	if invalid := checkStockRequest(m.GetStockTxId(), m.GetItems()); invalid != nil {
		return invalid, nil
	}
	items, bad := parseItems(m.GetItems())
	if bad != "" {
		return stockResponse(statusSystemError, "參數格式錯誤: "+bad), nil
	}
	err := s.catalog.RestoreStock(ctx, RestoreKey(m.GetStockTxId()), m.GetStockTxId(), items)
	switch {
	case err == nil:
		return stockResponse(statusSuccess, "庫存歸還成功"), nil
	case errors.Is(err, catalog.ErrDeductionNotFound):
		return stockResponse(statusNoopNotFound, "無對應扣減記錄，視為補償成功"), nil
	case errors.Is(err, catalog.ErrInvalidStockInput), errors.Is(err, catalog.ErrIdempotencyKeyReused), errors.Is(err, catalog.ErrRestoreExceedsDeduction):
		s.log.Warn("catalogserver：RestoreStock 請求不合法", "stock_tx_id", m.GetStockTxId(), "err", err)
		return stockResponse(statusSystemError, "參數格式錯誤: "+err.Error()), nil
	default:
		s.log.Error("catalogserver：RestoreStock 失敗", "stock_tx_id", m.GetStockTxId(), "err", err)
		return stockResponse(statusSystemError, "系統錯誤"), nil
	}
}

func listPrice(s catalog.SkuSnapshot) int64 {
	if s.CompareAtPrice != nil {
		return *s.CompareAtPrice
	}
	return s.Price
}

func (s *Server) GetProductSimple(ctx context.Context, req *connect.Request[pb.GetProductSimpleRequest]) (*connect.Response[pb.GetProductSimpleResponse], error) {
	reply := func(code int32, msg string, data *pb.ProductSimpleInfo) (*connect.Response[pb.GetProductSimpleResponse], error) {
		return connect.NewResponse(&pb.GetProductSimpleResponse{Code: code, Message: msg, Data: data}), nil
	}
	raw := req.Msg.GetSkuId()
	if raw == "" {
		return reply(codeInvalidParam, "sku_id 不可為空", nil)
	}
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil() {
		return reply(codeInvalidParam, "sku_id 不是 UUID", nil)
	}
	snaps, err := s.catalog.SkuCartInfo(ctx, []uuid.UUID{id})
	if err != nil {
		return nil, connectError(err)
	}
	snap, ok := snaps[id]
	if !ok {
		return reply(codeNotFound, "SKU 不存在", nil)
	}
	return reply(codeOK, "success", &pb.ProductSimpleInfo{
		SkuId: id.String(), StoreId: strconv.FormatInt(snap.StoreID, 10), IsActive: snap.Active, Name: snap.ProductTitle,
		Price: strconv.FormatInt(snap.Price, 10), ListPrice: strconv.FormatInt(listPrice(snap), 10),
		MaxLimit: strconv.Itoa(int(snap.StockQty)), ProductId: snap.ProductID.String(), SkuName: snap.SkuName, ImageObjectKey: snap.CoverKey,
	})
}

func parseIDs(raw []string) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(raw))
	for _, r := range raw {
		if id, err := uuid.Parse(r); err == nil && id != uuid.Nil() && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func (s *Server) BatchGetSkuCartInfo(ctx context.Context, req *connect.Request[pb.BatchGetSkuCartInfoRequest]) (*connect.Response[pb.BatchGetSkuCartInfoResponse], error) {
	raw := req.Msg.GetSkuIds()
	if len(raw) > maxCartSkus {
		return connect.NewResponse(&pb.BatchGetSkuCartInfoResponse{Code: codeInvalidParam, Message: "SKU ID 數量不可超過 200"}), nil
	}
	out := &pb.BatchGetSkuCartInfoResponse{Code: codeOK, Message: "查詢成功", Skus: map[string]*pb.SkuCartInfo{}}
	ids := parseIDs(raw)
	if len(ids) == 0 {
		return connect.NewResponse(out), nil
	}
	snaps, err := s.catalog.SkuCartInfo(ctx, ids)
	if err != nil {
		return nil, connectError(err)
	}
	for id, snap := range snaps {
		out.Skus[id.String()] = &pb.SkuCartInfo{
			StockQty: strconv.Itoa(int(snap.StockQty)), Price: strconv.FormatInt(snap.Price, 10),
			ListPrice: strconv.FormatInt(listPrice(snap), 10), IsActive: snap.Active,
		}
	}
	return connect.NewResponse(out), nil
}

func (s *Server) BatchGetProductForCheckout(ctx context.Context, req *connect.Request[pb.BatchGetProductForCheckoutRequest]) (*connect.Response[pb.BatchGetProductForCheckoutResponse], error) {
	raw := req.Msg.GetSkuIds()
	if len(raw) > maxCheckoutSkus {
		return connect.NewResponse(&pb.BatchGetProductForCheckoutResponse{Code: codeInvalidParam}), nil
	}
	out := &pb.BatchGetProductForCheckoutResponse{Code: codeOK, Data: map[string]*pb.ProductForCheckoutInfo{}}
	ids := parseIDs(raw)
	if len(ids) == 0 {
		return connect.NewResponse(out), nil
	}
	snaps, err := s.catalog.CheckoutSnapshot(ctx, ids)
	if err != nil {
		return nil, connectError(err)
	}
	for id, snap := range snaps {
		info := &pb.ProductForCheckoutInfo{
			SkuId: id.String(), ProductId: snap.ProductID.String(), StoreId: strconv.FormatInt(snap.StoreID, 10), IsActive: snap.Active,
			Price: strconv.FormatInt(snap.Price, 10), ListPrice: strconv.FormatInt(listPrice(snap), 10),
			StockQty: strconv.Itoa(int(snap.StockQty)), SkuName: snap.SkuName, ProductName: snap.ProductTitle, ImageObjectKey: snap.CoverKey,
		}
		if snap.CompareAtPrice != nil {
			info.SalePrice = strconv.FormatInt(snap.Price, 10)
		}
		out.Data[id.String()] = info
	}
	return connect.NewResponse(out), nil
}
