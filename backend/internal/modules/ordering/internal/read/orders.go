package read

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

var (
	earliestPlacedAt = time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	latestPlacedAt   = time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	lastOrderID      = ids.From[ids.OrderID](lastAfterSaleID)
	lastAfterSaleID  = uuid.UUID{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
)

func (s *Service) ListOrders(ctx context.Context, buyerID ids.BuyerID, f model.OrderFilter, after *model.OrderCursor, size int32) (model.OrderPage, error) {
	if buyerID.IsZero() {
		return model.OrderPage{}, fmt.Errorf("ordering/read: invalid buyer %s", buyerID)
	}
	if err := checkOrderPageSize(size); err != nil {
		return model.OrderPage{}, err
	}
	from := f.PlacedFrom
	if from.IsZero() {
		from = earliestPlacedAt
	}
	at, id := seek(after)
	q := s.q(ctx)
	rows, err := q.ListBuyerOrderPage(ctx, store.ListBuyerOrderPageParams{
		BuyerID: buyerID, Statuses: statusStrings(f.Statuses), PlacedFrom: from, KeywordPattern: keywordPattern(f.Keyword), AfterPlacedAt: at, AfterID: id.UUID(), PageLimit: size + 1,
	})
	if err != nil {
		return model.OrderPage{}, err
	}
	orders := make([]model.Order, len(rows))
	for i, r := range rows {
		orders[i] = toOrder(r.OrderingOrder)
	}
	return s.page(ctx, orders, size)
}

func (s *Service) ListSellerOrders(ctx context.Context, storeID ids.StoreID, f model.SellerOrderFilter, after *model.OrderCursor, size int32) (model.OrderPage, error) {
	if storeID.IsZero() {
		return model.OrderPage{}, fmt.Errorf("ordering/read: invalid store %s", storeID)
	}
	if err := checkOrderPageSize(size); err != nil {
		return model.OrderPage{}, err
	}
	from, to := f.PlacedFrom, f.PlacedTo
	if from.IsZero() {
		from = earliestPlacedAt
	}
	if to.IsZero() {
		to = latestPlacedAt
	}
	at, id := seek(after)
	rows, err := s.q(ctx).ListStoreOrderPage(ctx, store.ListStoreOrderPageParams{
		StoreID: storeID, Statuses: statusStrings(f.Statuses), BuyerID: db.NullID(f.BuyerID.UUID()), PlacedFrom: from, PlacedTo: to,
		MatchRecipient: f.MatchRecipient, KeywordPattern: keywordPattern(f.Keyword), AfterPlacedAt: at, AfterID: id.UUID(), PageLimit: size + 1,
	})
	if err != nil {
		return model.OrderPage{}, err
	}
	orders := make([]model.Order, len(rows))
	for i, r := range rows {
		orders[i] = toOrder(r.OrderingOrder)
	}
	page, err := s.page(ctx, orders, size)
	if err != nil {
		return model.OrderPage{}, err
	}
	for i := range page.Orders {
		maskForStore(&page.Orders[i])
	}
	return page, nil
}

func (s *Service) SearchOrders(ctx context.Context, f model.SearchOrderFilter, after *model.OrderCursor, size int32) (model.OrderPage, error) {
	if err := checkOrderPageSize(size); err != nil {
		return model.OrderPage{}, err
	}
	at, id := seek(after)
	rows, err := s.q(ctx).SearchOrderPage(ctx, store.SearchOrderPageParams{
		OrderNo: f.OrderNo, BuyerID: db.NullID(f.BuyerID.UUID()), StoreID: ids.UUIDPtr(db.NullID(f.StoreID)), Statuses: statusStrings(f.Statuses),
		AfterPlacedAt: at, AfterID: id.UUID(), PageLimit: size + 1,
	})
	if err != nil {
		return model.OrderPage{}, err
	}
	orders := make([]model.Order, len(rows))
	for i, r := range rows {
		orders[i] = toOrder(r.OrderingOrder)
	}
	return s.page(ctx, orders, size)
}

func (s *Service) BuyerOrderView(ctx context.Context, buyerID ids.BuyerID, orderNo string) (model.OrderDetail, error) {
	return s.detail(ctx, func(ctx context.Context) (store.OrderingOrder, error) {
		r, err := s.q(ctx).GetBuyerOrder(ctx, store.GetBuyerOrderParams{OrderNo: orderNo, BuyerID: buyerID})
		return r.OrderingOrder, err
	})
}

func (s *Service) StoreOrder(ctx context.Context, storeID ids.StoreID, orderNo string) (model.Order, error) {
	r, err := s.q(ctx).GetStoreOrder(ctx, store.GetStoreOrderParams{OrderNo: orderNo, StoreID: storeID})
	if err != nil {
		return model.Order{}, notFound(ctx, err)
	}
	o := toOrder(r.OrderingOrder)
	maskForStore(&o)
	return o, nil
}

func (s *Service) SellerOrderView(ctx context.Context, storeID ids.StoreID, orderNo string) (model.OrderDetail, error) {
	d, err := s.detail(ctx, func(ctx context.Context) (store.OrderingOrder, error) {
		r, err := s.q(ctx).GetStoreOrder(ctx, store.GetStoreOrderParams{OrderNo: orderNo, StoreID: storeID})
		return r.OrderingOrder, err
	})
	if err != nil {
		return model.OrderDetail{}, err
	}
	maskForStore(&d.Order)
	return d, nil
}

func (s *Service) AdminOrderView(ctx context.Context, orderNo string) (model.AdminOrderDetail, error) {
	var out model.AdminOrderDetail
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		r, err := s.q(ctx).GetAnyOrder(ctx, orderNo)
		if err != nil {
			return notFound(ctx, err)
		}
		if out.OrderDetail, err = s.detailOf(ctx, r.OrderingOrder); err != nil {
			return err
		}
		afterSales, err := s.OrderAfterSales(ctx, []ids.OrderID{r.OrderingOrder.ID})
		out.AfterSales = afterSales[r.OrderingOrder.ID]
		return err
	})
	if err != nil {
		return model.AdminOrderDetail{}, err
	}
	return out, nil
}

func (s *Service) BuyerOrderStatusCounts(ctx context.Context, buyerID ids.BuyerID) (map[model.Status]int64, error) {
	rows, err := s.q(ctx).CountBuyerOrderStatuses(ctx, buyerID)
	if err != nil {
		return nil, err
	}
	out := make(map[model.Status]int64, len(rows))
	for _, r := range rows {
		out[model.Status(r.Status)] = r.Total
	}
	return out, nil
}

func (s *Service) detail(ctx context.Context, load func(context.Context) (store.OrderingOrder, error)) (model.OrderDetail, error) {
	var out model.OrderDetail
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		row, err := load(ctx)
		if err != nil {
			return notFound(ctx, err)
		}
		out, err = s.detailOf(ctx, row)
		return err
	})
	if err != nil {
		return model.OrderDetail{}, err
	}
	return out, nil
}

func (s *Service) detailOf(ctx context.Context, row store.OrderingOrder) (model.OrderDetail, error) {
	out := model.OrderDetail{Order: toOrder(row)}
	orders := []model.Order{out.Order}
	if err := s.attachLines(ctx, orders); err != nil {
		return model.OrderDetail{}, err
	}
	out.Order = orders[0]
	shipments, err := s.OrderShipments(ctx, []ids.OrderID{row.ID})
	if err != nil {
		return model.OrderDetail{}, err
	}
	out.Shipments = shipments[row.ID]
	c, err := s.q(ctx).GetOrderCancellation(ctx, row.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return model.OrderDetail{}, err
	}
	out.Cancellation = &model.OrderCancellation{
		Role: model.CancellationRole(c.Role), Reason: model.CancellationReason(deref(c.ReasonCode)), Remark: deref(c.Remark), CreatedAt: c.CreatedAt.UTC(),
	}
	return out, nil
}

func (s *Service) OrderShipments(ctx context.Context, orderIDs []ids.OrderID) (map[ids.OrderID][]model.OrderShipment, error) {
	out := make(map[ids.OrderID][]model.OrderShipment, len(orderIDs))
	if len(orderIDs) == 0 {
		return out, nil
	}
	rows, err := s.q(ctx).ListOrderShipments(ctx, ids.UUIDs(orderIDs))
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.OrderID] = append(out[r.OrderID], model.OrderShipment{
			Carrier: model.Carrier(r.CarrierCode), CarrierName: deref(r.CarrierName), TrackingNo: r.TrackingNo, ShippedAt: r.ShippedAt.UTC(),
		})
	}
	return out, nil
}

func (s *Service) OrderAfterSales(ctx context.Context, orderIDs []ids.OrderID) (map[ids.OrderID]model.AfterSales, error) {
	out := make(map[ids.OrderID]model.AfterSales, len(orderIDs))
	if len(orderIDs) == 0 {
		return out, nil
	}
	q := s.q(ctx)
	photos, err := q.ListOrderAfterSaleEvidence(ctx, ids.UUIDs(orderIDs))
	if err != nil {
		return nil, err
	}
	evidence := make(map[uuid.UUID][]model.AfterSaleEvidence, len(photos))
	for _, p := range photos {
		evidence[p.AfterSaleID] = append(evidence[p.AfterSaleID], model.AfterSaleEvidence{ID: p.ID, AssetID: p.AssetID, Role: model.EvidenceRole(p.Role)})
	}
	returns, err := q.ListOrderReturnRequests(ctx, ids.UUIDs(orderIDs))
	if err != nil {
		return nil, err
	}
	for _, r := range returns {
		a := out[r.OrderID]
		a.ReturnRequests = append(a.ReturnRequests, model.ReturnRequest{
			ID: r.ID, Status: model.ReturnStatus(r.Status), Reason: model.ReturnReasonCode(r.ReasonCode), Description: deref(r.Description),
			RequestedAt: r.RequestedAt.UTC(), RespondDueAt: r.RespondDueAt.UTC(), RespondedAt: utc(r.RespondedAt), RejectReason: deref(r.RejectReason),
			ShipBackDueAt: utc(r.ShipBackDueAt), ReturnCarrier: model.Carrier(deref(r.ReturnCarrierCode)), ReturnTrackingNo: deref(r.ReturnTrackingNo),
			ShippedBackAt: utc(r.ShippedBackAt), ConfirmDueAt: utc(r.ConfirmDueAt), ReceivedAt: utc(r.ReceivedAt), RefundAmount: r.RefundAmount,
			ShortRefundReason: deref(r.ShortRefundReason), ClosedAt: utc(r.ClosedAt),
			ReturnAddress: returnAddress(r), ShippingPayer: model.ReturnShippingPayer(deref(r.ReturnShippingPayer)),
			ReturnCarrierName: deref(r.ReturnCarrierName), ConfirmExtendedAt: utc(r.ConfirmExtendedAt), ReceivedBy: model.ReturnReceivedBy(deref(r.ReceivedBy)),
			RefundRevoked: r.RefundRevoked,
		})
		added := &a.ReturnRequests[len(a.ReturnRequests)-1]
		for _, e := range evidence[r.ID.UUID()] {
			added.AddEvidence(e)
		}
		out[r.OrderID] = a
	}
	reports, err := q.ListOrderNotReceivedReports(ctx, ids.UUIDs(orderIDs))
	if err != nil {
		return nil, err
	}
	for _, r := range reports {
		a := out[r.OrderID]
		a.NotReceivedReports = append(a.NotReceivedReports, model.NotReceivedReport{
			ID: r.ID, Status: model.NotReceivedStatus(r.Status), ReasonCode: deref(r.ReasonCode), Description: deref(r.Description),
			ReportedAt: r.ReportedAt.UTC(), RespondDueAt: r.RespondDueAt.UTC(), RespondedAt: utc(r.RespondedAt),
			RejectReason: deref(r.RejectReason), ClosedAt: utc(r.ClosedAt), RefundAmount: r.RefundAmount, RefundRevoked: r.RefundRevoked,
		})
		out[r.OrderID] = a
	}
	sellerRefunds, err := q.ListOrderSellerRefunds(ctx, ids.UUIDs(orderIDs))
	if err != nil {
		return nil, err
	}
	for _, r := range sellerRefunds {
		a := out[r.OrderID]
		a.SellerRefunds = append(a.SellerRefunds, model.SellerRefund{ID: r.ID, Amount: r.Amount, Reason: r.Reason, CreatedAt: r.CreatedAt.UTC()})
		out[r.OrderID] = a
	}
	return out, nil
}

func returnAddress(r store.ListOrderReturnRequestsRow) *model.ShippingRecipient {
	if r.ReturnAddressLine1 == nil {
		return nil
	}
	return &model.ShippingRecipient{
		ReceiverName: deref(r.ReturnReceiverName), ReceiverPhone: deref(r.ReturnReceiverPhone),
		Destination: postaladdr.Address{
			RegionCode: deref(r.ReturnRegionCode), PostalCode: deref(r.ReturnPostalCode),
			AdministrativeArea: deref(r.ReturnAdministrativeArea), Locality: deref(r.ReturnLocality),
			Lines: addressLines(*r.ReturnAddressLine1, r.ReturnAddressLine2),
		},
	}
}

func (s *Service) page(ctx context.Context, orders []model.Order, size int32) (model.OrderPage, error) {
	out := model.OrderPage{Orders: orders}
	if len(orders) > int(size) {
		out.Orders = orders[:size]
		last := out.Orders[size-1]
		out.Next = &model.OrderCursor{PlacedAt: last.PlacedAt, ID: last.ID}
	}
	if err := s.attachLines(ctx, out.Orders); err != nil {
		return model.OrderPage{}, err
	}
	return out, nil
}

func (s *Service) attachLines(ctx context.Context, orders []model.Order) error {
	if len(orders) == 0 {
		return nil
	}
	orderIDs := make([]ids.OrderID, len(orders))
	index := make(map[ids.OrderID]int, len(orders))
	for i, o := range orders {
		orderIDs[i] = o.ID
		index[o.ID] = i
	}
	rows, err := s.q(ctx).ListOrderLines(ctx, ids.UUIDs(orderIDs))
	if err != nil {
		return err
	}
	for _, r := range rows {
		i := index[r.OrderID]
		orders[i].Items = append(orders[i].Items, model.OrderLine{
			ID: r.ID, SkuID: r.SkuID, ProductID: r.ProductID, ProductTitle: r.ProductTitle, SkuName: r.SkuName,
			Quantity: r.Quantity, Unit: deref(r.Unit), UnitPrice: r.UnitPrice, LineTotal: r.LineTotal,
		})
	}
	refunded, err := s.q(ctx).ListFullyRefundedOrderIDs(ctx, ids.UUIDs(orderIDs))
	if err != nil {
		return err
	}
	for _, id := range refunded {
		orders[index[id]].FullyRefunded = true
	}
	return nil
}

func toOrder(r store.OrderingOrder) model.Order {
	return model.Order{
		ID: r.ID, OrderNo: r.OrderNo, BuyerID: r.BuyerID, StoreID: r.StoreID, Source: model.SourceKind(r.SourceKind), Status: model.Status(r.Status),
		Currency: r.Currency, ItemsSubtotal: r.ItemsSubtotal, ShippingFee: r.ShippingFee, DiscountAmount: r.DiscountAmount, PayableAmount: r.PayableAmount,
		Recipient: model.Recipient{
			Name: deref(r.ReceiverName), Phone: deref(r.ReceiverPhone),
			Address: postaladdr.Address{
				RegionCode: r.RegionCode, PostalCode: deref(r.PostalCode), AdministrativeArea: r.AdministrativeArea, Locality: r.Locality,
				Lines: orderAddressLines(r.AddressLine1, r.AddressLine2),
			},
		},
		BuyerNote: r.BuyerNote, ShippingOptionName: deref(r.ShippingOptionName), HandlingDays: r.HandlingDays,
		PlacedAt: r.PlacedAt.UTC(), PaymentDueAt: r.PaymentDueAt.UTC(), PaidAt: utc(r.PaidAt), HandlingDueAt: utc(r.HandlingDueAt),
		ShippedAt: utc(r.ShippedAt), ReceiptConfirmedAt: utc(r.ReceiptConfirmedAt), CompletionDueAt: utc(r.CompletionDueAt),
		CompletedAt: utc(r.CompletedAt), CancelledAt: utc(r.CancelledAt), PersonalDataClearedAt: utc(r.PersonalDataClearedAt), RecipientHiddenAt: utc(r.RecipientHiddenAt),
	}
}

func orderAddressLines(first, second *string) []string {
	if first == nil {
		return nil
	}
	return addressLines(*first, second)
}

func addressLines(first string, second *string) []string {
	if second == nil {
		return []string{first}
	}
	return []string{first, *second}
}

func checkOrderPageSize(size int32) error {
	if size < 1 || size > model.MaxOrderPageSize {
		return fmt.Errorf("ordering/read: invalid page size %d", size)
	}
	return nil
}

func seek(after *model.OrderCursor) (time.Time, ids.OrderID) {
	if after == nil {
		return latestPlacedAt, lastOrderID
	}
	return after.PlacedAt, after.ID
}

func statusStrings(statuses []model.Status) []string {
	out := make([]string, 0, len(statuses))
	for _, status := range statuses {
		out = append(out, string(status))
	}
	return out
}

func keywordPattern(keyword string) string {
	keyword = trimtext.Trim(keyword)
	if keyword == "" {
		return ""
	}
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(keyword) + "%"
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC()
	return &v
}

func deref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
