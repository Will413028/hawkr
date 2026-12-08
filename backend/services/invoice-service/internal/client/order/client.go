package order

import (
	"context"
	stderrors "errors"
	"fmt"
	"strconv"
	"time"

	"github.com/Will413028/hawkr/go-pkg/grpcclient"
	"github.com/Will413028/hawkr/go-pkg/middleware/grpc/interceptor"
	pb "github.com/Will413028/hawkr/go-pkg/proto/order"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	invoicemq "github.com/Will413028/hawkr/invoice-service/internal/mq"
	"github.com/google/uuid"
	"go.uber.org/fx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var ErrOrderSnapshotNotFound = stderrors.New("invoice: order invoice snapshot not found")

var ErrOrderSnapshotVersionConflict = stderrors.New("invoice: order invoice snapshot version conflict")

const DefaultDeadline = 3 * time.Second

type Client struct {
	stub     pb.OrderServiceClient
	prefs    BuyerPreferenceReader
	deadline time.Duration
}

var _ invoicemq.OrderFactsClient = (*Client)(nil)

func NewClient(lc fx.Lifecycle, addr string, prefs BuyerPreferenceReader) (*Client, error) {
	if addr == "" {
		return nil, fmt.Errorf("invoice: order peer addr is empty (ORDER_SERVICE_ADDR)")
	}
	if prefs == nil {
		return nil, fmt.Errorf("invoice: order client requires a BuyerPreferenceReader (carrier resolution, 58 §5.4.3)")
	}
	conn, err := grpcclient.Dial(addr,
		grpc.WithUnaryInterceptor(interceptor.InternalAuthClientInterceptor("invoice-service", false)),
		grpc.WithStatsHandler(interceptor.OTelClientStatsHandler()),
	)
	if err != nil {
		return nil, fmt.Errorf("invoice: dial order-service %s: %w", addr, err)
	}
	lc.Append(fx.Hook{OnStop: func(context.Context) error { return conn.Close() }})
	return NewClientWithStub(pb.NewOrderServiceClient(conn), prefs, DefaultDeadline), nil
}

func NewClientWithStub(stub pb.OrderServiceClient, prefs BuyerPreferenceReader, deadline time.Duration) *Client {
	if deadline <= 0 {
		deadline = DefaultDeadline
	}
	return &Client{stub: stub, prefs: prefs, deadline: deadline}
}

func (c *Client) GetOrderInvoiceSnapshot(ctx context.Context, orderNo string, buyerID int64) (invoicemq.OrderFacts, error) {
	if orderNo == "" {
		return invoicemq.OrderFacts{}, fmt.Errorf("invoice: get order invoice snapshot: empty order_no")
	}

	callCtx, cancel := context.WithTimeout(ctx, c.deadline)
	defer cancel()

	resp, err := c.stub.GetOrderInvoiceSnapshotInternal(callCtx,
		&pb.GetOrderInvoiceSnapshotInternalRequest{OrderNo: orderNo})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return invoicemq.OrderFacts{}, fmt.Errorf("%w (order_no=%s)", ErrOrderSnapshotNotFound, orderNo)
		}
		return invoicemq.OrderFacts{}, fmt.Errorf("invoice: get order invoice snapshot (order_no=%s): %w", orderNo, err)
	}
	if code := resp.GetCode(); code != 0 {
		return invoicemq.OrderFacts{}, fmt.Errorf(
			"invoice: get order invoice snapshot (order_no=%s): downstream code=%d message=%q: %w",
			orderNo, code, resp.GetMessage(), ErrOrderSnapshotNotFound)
	}
	data := resp.GetData()
	if data == nil {
		return invoicemq.OrderFacts{}, fmt.Errorf(
			"invoice: get order invoice snapshot (order_no=%s): code=0 with nil data: %w", orderNo, ErrOrderSnapshotNotFound)
	}

	facts, err := mapSnapshot(data)
	if err != nil {
		return invoicemq.OrderFacts{}, fmt.Errorf("invoice: get order invoice snapshot (order_no=%s): %w", orderNo, err)
	}

	prefID, err := parseOptionalID(data.GetBuyerInvoicePreferenceId(), "buyer_invoice_preference_id")
	if err != nil {
		return invoicemq.OrderFacts{}, fmt.Errorf("invoice: get order invoice snapshot (order_no=%s): %w", orderNo, err)
	}
	res, err := resolveCarrier(ctx, c.prefs,
		data.GetCarrierSelectionMode(), prefID, buyerID,
		data.GetBuyerTaxId(), data.GetBuyerTitle(), data.GetDonationCode())
	if err != nil {
		return invoicemq.OrderFacts{}, fmt.Errorf("invoice: get order invoice snapshot (order_no=%s): %w", orderNo, err)
	}

	facts.CarrierType = res.CarrierType
	facts.CarrierID1 = res.CarrierID1
	facts.CarrierID2 = res.CarrierID2
	facts.DonationCode = res.DonationCode
	facts.BuyerTaxID = res.BuyerTaxID
	facts.BuyerTitle = res.BuyerTitle
	facts.PreferenceOwnershipMismatch = res.OwnershipMismatch
	return facts, nil
}

func (c *Client) ReviseOrderInvoiceSnapshot(ctx context.Context, in domain.ReviseSnapshotInput) (int64, error) {
	if in.OrderNo == "" {
		return 0, fmt.Errorf("invoice: revise order invoice snapshot: empty order_no")
	}
	if in.IdempotencyKey == "" {
		return 0, fmt.Errorf("invoice: revise order invoice snapshot (order_no=%s): empty idempotency_key", in.OrderNo)
	}

	callCtx, cancel := context.WithTimeout(ctx, c.deadline)
	defer cancel()

	resp, err := c.stub.ReviseOrderInvoiceSnapshotInternal(callCtx, &pb.ReviseOrderInvoiceSnapshotInternalRequest{
		OrderNo:                  in.OrderNo,
		ExpectedSnapshotVersion:  strconv.FormatInt(in.ExpectedSnapshotVersion, 10),
		InvoiceKind:              in.InvoiceKind,
		CarrierSelectionMode:     in.CarrierSelectionMode,
		BuyerInvoicePreferenceId: formatOptionalID(in.BuyerInvoicePreferenceID),
		BuyerTaxId:               in.BuyerTaxID,
		BuyerTitle:               in.BuyerTitle,
		DonationCode:             in.DonationCode,
		IdempotencyKey:           in.IdempotencyKey,
	})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return 0, fmt.Errorf("%w (order_no=%s)", ErrOrderSnapshotNotFound, in.OrderNo)
		}
		return 0, fmt.Errorf("invoice: revise order invoice snapshot (order_no=%s): %w", in.OrderNo, err)
	}
	switch code := resp.GetCode(); code {
	case 0:
	case orderSnapshotVersionConflictCode:
		return 0, fmt.Errorf("%w (order_no=%s expected_version=%d)",
			ErrOrderSnapshotVersionConflict, in.OrderNo, in.ExpectedSnapshotVersion)
	default:
		return 0, fmt.Errorf("invoice: revise order invoice snapshot (order_no=%s): downstream code=%d message=%q",
			in.OrderNo, code, resp.GetMessage())
	}

	raw := resp.GetSnapshotVersion()
	if raw == "" {
		return 0, fmt.Errorf(
			"invoice: revise order invoice snapshot (order_no=%s): code=0 with empty snapshot_version", in.OrderNo)
	}
	next, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invoice: revise order invoice snapshot (order_no=%s): bad snapshot_version %q: %w",
			in.OrderNo, raw, err)
	}
	if next <= in.ExpectedSnapshotVersion {
		return 0, fmt.Errorf(
			"invoice: revise order invoice snapshot (order_no=%s): snapshot_version %d not newer than %d",
			in.OrderNo, next, in.ExpectedSnapshotVersion)
	}
	return next, nil
}

const orderSnapshotVersionConflictCode int32 = 9308

func formatOptionalID(id int64) string {
	if id == 0 {
		return ""
	}
	return strconv.FormatInt(id, 10)
}

func mapSnapshot(d *pb.OrderInvoiceSnapshotData) (invoicemq.OrderFacts, error) {
	version, err := parseRequiredInt(d.GetSnapshotVersion(), "snapshot_version")
	if err != nil {
		return invoicemq.OrderFacts{}, err
	}
	if version < 1 {
		return invoicemq.OrderFacts{}, fmt.Errorf("snapshot_version must be >= 1, got %d", version)
	}
	original, err := parseRequiredInt(d.GetTotalOriginalAmount(), "total_original_amount")
	if err != nil {
		return invoicemq.OrderFacts{}, err
	}
	shipping, err := parseRequiredInt(d.GetShippingFee(), "shipping_fee")
	if err != nil {
		return invoicemq.OrderFacts{}, err
	}
	discount, err := parseRequiredInt(d.GetDiscountAmount(), "discount_amount")
	if err != nil {
		return invoicemq.OrderFacts{}, err
	}
	actual, err := parseRequiredInt(d.GetTotalActualAmount(), "total_actual_amount")
	if err != nil {
		return invoicemq.OrderFacts{}, err
	}

	items, err := mapItems(d.GetItems())
	if err != nil {
		return invoicemq.OrderFacts{}, err
	}

	funding := fundingFromWire(d.GetDiscountFunding())

	return invoicemq.OrderFacts{
		SnapshotVersion: int32(version), //nolint:gosec // 值域由上面的 >= 1 與 chk_ois_version 守
		Snapshot: domain.OrderSnapshot{
			TotalOriginalAmount: original,
			ShippingFee:         shipping,
			DiscountAmount:      discount,
			TotalActualAmount:   actual,
			DiscountFunding:     funding,
			Items:               items,
		},
		NotifyEmail:               d.GetNotifyEmail(),
		HasPlatformFundedDiscount: discount > 0 && funding != domain.DiscountFundingSeller,
		IsConsolidatedOrder:       d.GetIsConsolidatedOrder(),
	}, nil
}

func mapItems(in []*pb.OrderInvoiceSnapshotItem) ([]domain.OrderItem, error) {
	out := make([]domain.OrderItem, 0, len(in))
	for i, it := range in {
		itemID, err := parseRequiredInt(it.GetOrderItemId(), fmt.Sprintf("items[%d].order_item_id", i))
		if err != nil {
			return nil, err
		}
		skuID, err := parseOptionalUUID(it.GetSkuId(), fmt.Sprintf("items[%d].sku_id", i))
		if err != nil {
			return nil, err
		}
		qty, err := parseRequiredInt(it.GetQuantity(), fmt.Sprintf("items[%d].quantity", i))
		if err != nil {
			return nil, err
		}
		unit, err := parseRequiredInt(it.GetUnitPrice(), fmt.Sprintf("items[%d].unit_price", i))
		if err != nil {
			return nil, err
		}
		if qty <= 0 || qty > 1<<31-1 {
			return nil, fmt.Errorf("items[%d].quantity out of range: %d", i, qty)
		}
		out = append(out, domain.OrderItem{
			OrderItemID: itemID,
			SkuID:       skuID,
			ProductName: it.GetProductName(),
			SkuName:     it.GetSkuName(),
			Quantity:    int32(qty), //nolint:gosec // 值域由上一行守
			UnitPrice:   unit,
		})
	}
	return out, nil
}

func fundingFromWire(s string) domain.DiscountFunding {
	switch s {
	case "SELLER":
		return domain.DiscountFundingSeller
	case "PLATFORM":
		return domain.DiscountFundingPlatform
	default:
		return domain.DiscountFundingUnknown
	}
}

func parseRequiredInt(s, field string) (int64, error) {
	if s == "" {
		return 0, fmt.Errorf("%s is empty (numeric fields are required, not optional)", field)
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s=%q is not an integer: %w", field, s, err)
	}
	return v, nil
}

func parseOptionalUUID(s, field string) (string, error) {
	if s == "" {
		return "", nil
	}
	v, err := uuid.Parse(s)
	if err != nil {
		return "", fmt.Errorf("%s=%q is not a UUID: %w", field, s, err)
	}
	return v.String(), nil
}

func parseOptionalID(s, field string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s=%q is not an integer: %w", field, s, err)
	}
	if v <= 0 {
		return 0, fmt.Errorf("%s=%q must be positive when present", field, s)
	}
	return v, nil
}
