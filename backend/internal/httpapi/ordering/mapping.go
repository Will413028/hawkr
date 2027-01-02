package ordering

import (
	"context"
	"fmt"
	"slices"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/Will413028/hawkr/backend/internal/httpapi/blocks"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/postal"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	modordering "github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/redact"
)

type ProductCards interface {
	ProductCards(ctx context.Context, at time.Time, idList []ids.ProductID, includeInactive bool) (map[ids.ProductID]catalog.ProductCard, error)
}

type views struct {
	images   rpc.Images
	products ProductCards
	buyers   blocks.BuyerDisplays
	cards    StoreCards
	now      func() time.Time
}

func (v views) lineImages(ctx context.Context, orders []modordering.Order) (map[ids.ProductID]*commonpb.Image, error) {
	var productIDs []ids.ProductID
	seen := map[ids.ProductID]bool{}
	for _, o := range orders {
		for _, line := range o.Items {
			if line.ProductID != nil && !seen[*line.ProductID] {
				seen[*line.ProductID] = true
				productIDs = append(productIDs, *line.ProductID)
			}
		}
	}
	out := make(map[ids.ProductID]*commonpb.Image, len(productIDs))
	for batch := range slices.Chunk(productIDs, catalog.MaxBatchIDs) {
		cards, err := v.products.ProductCards(ctx, v.now(), batch, true)
		if err != nil {
			return nil, fmt.Errorf("httpapi/ordering: read product covers: %w", err)
		}
		for id, card := range cards {
			if card.CoverKey == "" {
				continue
			}
			if err := rpc.ObjectKey(card.CoverKey); err != nil {
				return nil, err
			}
			out[id] = v.images.Image(card.CoverKey)
		}
	}
	return out, nil
}

func (v views) storeCards(ctx context.Context, orders []modordering.Order) (map[ids.StoreID]*commonpb.StoreCard, error) {
	var ids []ids.StoreID
	for _, o := range orders {
		if !slices.Contains(ids, o.StoreID) {
			ids = append(ids, o.StoreID)
		}
	}
	return storeCards(ctx, v.cards, v.images, ids)
}

func (v views) buyerViews(ctx context.Context, orders []modordering.Order) (map[ids.BuyerID]*pb.OrderBuyer, error) {
	var buyerIDs []ids.BuyerID
	for _, o := range orders {
		if !slices.Contains(buyerIDs, o.BuyerID) {
			buyerIDs = append(buyerIDs, o.BuyerID)
		}
	}
	rows, err := blocks.BuyerViews(ctx, v.buyers, buyerIDs)
	if err != nil {
		return nil, fmt.Errorf("httpapi/ordering: read buyer names: %w", err)
	}
	out := make(map[ids.BuyerID]*pb.OrderBuyer, len(rows))
	for id, row := range rows {
		out[id] = &pb.OrderBuyer{BuyerId: id.String(), DisplayName: row.DisplayName, Deleted: row.Deleted}
	}
	return out, nil
}

var reviewStates = map[review.ItemState]pb.OrderLineReviewState{
	review.ItemReviewable:    pb.OrderLineReviewState_ORDER_LINE_REVIEW_STATE_REVIEWABLE,
	review.ItemReviewed:      pb.OrderLineReviewState_ORDER_LINE_REVIEW_STATE_REVIEWED,
	review.ItemNotReviewable: pb.OrderLineReviewState_ORDER_LINE_REVIEW_STATE_NOT_REVIEWABLE,
}

func toLines(o modordering.Order, images map[ids.ProductID]*commonpb.Image, states map[uuid.UUID]review.ItemState) ([]*pb.OrderLine, error) {
	amounts := rpc.NewAmounts(o.Currency)
	out := make([]*pb.OrderLine, len(o.Items))
	for i, line := range o.Items {
		l := &pb.OrderLine{
			Id: line.ID.String(), ProductTitle: line.ProductTitle, SkuName: line.SkuName, Quantity: line.Quantity, Unit: rpc.OptionalUnit(line.Unit),
			LineTotal: amounts.Of(line.LineTotal), ReviewState: reviewStates[states[line.ID]],
		}
		if line.UnitPrice != nil {
			l.UnitPrice = amounts.Of(*line.UnitPrice)
		}
		if line.ProductID != nil {
			l.ProductId = line.ProductID.String()
			l.Image = images[*line.ProductID]
		}
		if line.SkuID != nil {
			l.SkuId = line.SkuID.String()
		}
		out[i] = l
	}
	return out, amounts.Err()
}

func toAmounts(o modordering.Order) (*pb.OrderAmounts, error) {
	amounts := rpc.NewAmounts(o.Currency)
	out := &pb.OrderAmounts{
		ItemsSubtotal: amounts.Of(o.ItemsSubtotal), ShippingFee: amounts.Of(o.ShippingFee),
		DiscountAmount: amounts.Of(o.DiscountAmount), PayableAmount: amounts.Of(o.PayableAmount),
	}
	return out, amounts.Err()
}

func toRecipient(r modordering.Recipient) *pb.OrderRecipient {
	return &pb.OrderRecipient{Name: r.Name, Phone: r.Phone, Address: postal.ToProto(r.Address)}
}

func toMaskedRecipient(r modordering.Recipient) *pb.OrderRecipient {
	out := toRecipient(r)
	out.Name = redact.Name(r.Name)
	out.Phone = redact.Phone(r.Phone)
	out.Address = postal.ToProto(redact.Address(r.Address))
	return out
}

func toShipments(in []modordering.OrderShipment) []*pb.OrderShipment {
	out := make([]*pb.OrderShipment, len(in))
	for i, s := range in {
		out[i] = &pb.OrderShipment{Carrier: ToCarrier(s.Carrier), CarrierName: s.CarrierName, TrackingNo: s.TrackingNo, ShippedAt: timestamppb.New(s.ShippedAt)}
	}
	return out
}

func toCancellation(c *modordering.OrderCancellation) *pb.OrderCancellation {
	if c == nil {
		return nil
	}
	return &pb.OrderCancellation{
		Role:   rpc.EnumToProto[pb.OrderCancellationRole](c.Role),
		Reason: rpc.EnumToProto[pb.OrderCancellationReason](c.Reason),
		Remark: c.Remark, CancelledAt: timestamppb.New(c.CreatedAt),
	}
}

func optionalTime(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

func toTimeline(o modordering.Order) *pb.OrderTimeline {
	return &pb.OrderTimeline{
		PlacedAt: timestamppb.New(o.PlacedAt), PaymentDueAt: timestamppb.New(o.PaymentDueAt), PaidAt: optionalTime(o.PaidAt),
		HandlingDueAt: optionalTime(o.HandlingDueAt), ShippedAt: optionalTime(o.ShippedAt), ReceiptConfirmedAt: optionalTime(o.ReceiptConfirmedAt),
		CompletionDueAt: optionalTime(o.CompletionDueAt), CompletedAt: optionalTime(o.CompletedAt), CancelledAt: optionalTime(o.CancelledAt),
	}
}

func ToCarrier(c modordering.Carrier) pb.Carrier {
	for k, v := range carriers {
		if v == c {
			return k
		}
	}
	return pb.Carrier_CARRIER_UNSPECIFIED
}
