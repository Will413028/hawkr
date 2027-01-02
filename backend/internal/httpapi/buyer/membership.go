package buyer

import (
	"context"
	"math"
	"sort"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1/buyerv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type merchantCursor struct {
	Spent   int64       `json:"spent"`
	StoreID ids.StoreID `json:"store_id"`
}

type spendingCursor struct {
	OrderTime time.Time `json:"order_time"`
	OrderNo   string    `json:"order_no"`
}

func memberLess(a, b MerchantSummary) bool {
	spentA, spentB := a.Spent-a.Refunded, b.Spent-b.Refunded
	if spentA != spentB {
		return spentA > spentB
	}
	return a.StoreID.Compare(b.StoreID) > 0
}

func (h *App) ListMemberCards(ctx context.Context, req *connect.Request[pb.ListMemberCardsRequest]) (*connect.Response[pb.ListMemberCardsResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	pageSize, err := pagination.PageSize(req.Msg.GetPageSize(), 20, 100)
	if err != nil {
		return nil, err
	}
	s := rpc.PageScope(buyerv1connect.BuyerAppServiceListMemberCardsProcedure, buyerID)
	after, err := rpc.PageCursor[merchantCursor](s, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	if after != nil && (after.StoreID.IsZero() || after.Spent < 0) {
		return nil, rpc.DeveloperError(connect.CodeInvalidArgument, "page_token is not valid")
	}
	rows, err := h.ports.Orders.MerchantSummary(ctx, buyerID)
	if err != nil {
		return nil, apperr.ForUser(apperr.KindUnavailable, text.BuyerSpendingSummaryUnavailable(uitext.LocaleFrom(ctx)))
	}
	seen := map[ids.StoreID]bool{}
	for _, row := range rows {
		if row.StoreID.IsZero() || row.Spent < 0 || row.Refunded < 0 || row.Refunded > row.Spent || seen[row.StoreID] {
			return nil, apperr.DeveloperOnly(apperr.KindUnavailable, "the spending summary is malformed")
		}
		seen[row.StoreID] = true
	}
	sort.Slice(rows, func(i, j int) bool { return memberLess(rows[i], rows[j]) })
	start := 0
	if after != nil {
		for start < len(rows) {
			row := rows[start]
			if row.Spent-row.Refunded < after.Spent || row.Spent-row.Refunded == after.Spent && row.StoreID.Compare(after.StoreID) < 0 {
				break
			}
			start++
		}
	}
	rows = rows[start:]
	hasNext := len(rows) > int(pageSize)
	if hasNext {
		rows = rows[:pageSize]
	}
	storeIDs := make([]ids.StoreID, len(rows))
	for i, row := range rows {
		storeIDs[i] = row.StoreID
	}
	stores, err := h.storeCards(ctx, storeIDs)
	if err != nil {
		return nil, err
	}
	vips, err := h.ports.CRM.VIPStatuses(ctx, buyerID, storeIDs)
	if err != nil {
		return nil, apperr.ForUser(apperr.KindUnavailable, text.BuyerMembershipUnavailable(uitext.LocaleFrom(ctx)))
	}
	out := &pb.ListMemberCardsResponse{MemberCards: make([]*pb.MemberCard, len(rows))}
	for i, row := range rows {
		currency, err := h.storeCurrency(ctx, row.StoreID)
		if err != nil {
			return nil, err
		}
		amounts := rpc.NewAmounts(currency)
		out.MemberCards[i] = &pb.MemberCard{StoreId: row.StoreID.String(), Store: stores[row.StoreID], TotalSpent: amounts.Of(row.Spent - row.Refunded), Vip: vips[row.StoreID]}
		if err := amounts.Err(); err != nil {
			return nil, err
		}
	}
	if hasNext {
		last := rows[len(rows)-1]
		out.NextPageToken = rpc.TokenFor(s, merchantCursor{Spent: last.Spent - last.Refunded, StoreID: last.StoreID})
	}
	return connect.NewResponse(out), nil
}

func (h *App) storeCurrency(ctx context.Context, storeID ids.StoreID) (string, error) {
	currency, err := h.ports.Stores.StoreCurrency(ctx, storeID)
	if err != nil {
		return "", currencyUnavailable(ctx, err)
	}
	return currency, nil
}

func currencyUnavailable(ctx context.Context, err error) error {
	return apperr.WithCause(apperr.ForUser(apperr.KindUnavailable, text.BuyerStoreCurrencyUnavailable(uitext.LocaleFrom(ctx))), err)
}

func (h *App) spendingCurrency(ctx context.Context, storeID ids.StoreID, empty bool) (string, error) {
	currency, err := h.ports.Stores.StoreCurrency(ctx, storeID)
	if empty && apperr.KindOf(err) == apperr.KindNotFound {
		currency, _ = money.CurrencyForRegion(money.DefaultBuyerRegion)
		return currency, nil
	}
	if err != nil {
		return "", currencyUnavailable(ctx, err)
	}
	return currency, nil
}

func recordLess(a, b SpendingRecord) bool {
	if !a.OrderTime.Equal(b.OrderTime) {
		return a.OrderTime.After(b.OrderTime)
	}
	return a.OrderNo > b.OrderNo
}

func (h *App) allSpendingRecords(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) ([]SpendingRecord, error) {
	const batchSize = 100
	var rows []SpendingRecord
	var after *SpendingPosition
	seen := map[string]bool{}
	for {
		part, err := h.ports.Orders.SpendingRecords(ctx, buyerID, storeID, after, batchSize)
		if err != nil {
			return nil, apperr.ForUser(apperr.KindUnavailable, text.BuyerSpendingRecordsUnavailable(uitext.LocaleFrom(ctx)))
		}
		if len(part.Records) > batchSize || part.Next != nil && len(part.Records) == 0 {
			return nil, apperr.DeveloperOnly(apperr.KindUnavailable, "the spending record pages are inconsistent")
		}
		for _, row := range part.Records {
			if row.OrderNo == "" || row.OrderTime.IsZero() || row.Amount < 0 || row.Refunded < 0 || seen[row.OrderNo] {
				return nil, apperr.DeveloperOnly(apperr.KindUnavailable, "a spending record is malformed")
			}
			seen[row.OrderNo] = true
		}
		rows = append(rows, part.Records...)
		if part.Next == nil {
			return rows, nil
		}
		after = part.Next
	}
}

func addAmount(total, value int64) (int64, error) {
	if value > math.MaxInt64-total {
		return 0, apperr.DeveloperOnly(apperr.KindUnavailable, "the spending total is out of range")
	}
	return total + value, nil
}

func (h *App) ListSpendingRecords(ctx context.Context, req *connect.Request[pb.ListSpendingRecordsRequest]) (*connect.Response[pb.ListSpendingRecordsResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	storeID, err := rpc.ParseEntityID[ids.StoreID]("store_id", req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	pageSize, err := pagination.PageSize(req.Msg.GetPageSize(), 20, 100)
	if err != nil {
		return nil, err
	}
	s := rpc.PageScope(buyerv1connect.BuyerAppServiceListSpendingRecordsProcedure, buyerID) + "\x00" + storeID.String()
	after, err := rpc.PageCursor[spendingCursor](s, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	if after != nil && (after.OrderTime.IsZero() || after.OrderNo == "") {
		return nil, rpc.DeveloperError(connect.CodeInvalidArgument, "page_token is not valid")
	}
	rows, err := h.allSpendingRecords(ctx, buyerID, storeID)
	if err != nil {
		return nil, err
	}
	var spent, refunded int64
	for _, row := range rows {
		spent, err = addAmount(spent, row.Amount)
		if err != nil {
			return nil, err
		}
		refunded, err = addAmount(refunded, row.Refunded)
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(rows, func(i, j int) bool { return recordLess(rows[i], rows[j]) })
	start := 0
	if after != nil {
		key := SpendingRecord{OrderNo: after.OrderNo, OrderTime: after.OrderTime}
		for start < len(rows) && !recordLess(key, rows[start]) {
			start++
		}
	}
	rows = rows[start:]
	hasNext := len(rows) > int(pageSize)
	if hasNext {
		rows = rows[:pageSize]
	}
	currency, err := h.spendingCurrency(ctx, storeID, len(rows) == 0)
	if err != nil {
		return nil, err
	}
	amounts := rpc.NewAmounts(currency)
	out := &pb.ListSpendingRecordsResponse{Records: make([]*pb.SpendingRecord, len(rows)), TotalSpent: amounts.Of(spent), TotalRefunded: amounts.Of(refunded)}
	for i, row := range rows {
		out.Records[i] = &pb.SpendingRecord{OrderNumber: row.OrderNo, Amount: amounts.Of(row.Amount), RefundedAmount: amounts.Of(row.Refunded), CouponApplied: row.CouponApplied, OrderTime: timestamppb.New(row.OrderTime)}
	}
	if err := amounts.Err(); err != nil {
		return nil, err
	}
	if hasNext {
		last := rows[len(rows)-1]
		out.NextPageToken = rpc.TokenFor(s, spendingCursor{OrderTime: last.OrderTime, OrderNo: last.OrderNo})
	}
	return connect.NewResponse(out), nil
}
