package seller

import (
	"context"
	"math"
	"strconv"
	"time"
	"uuid"

	"connectrpc.com/connect"
	moneypb "google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/types/known/timestamppb"

	paymentpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/payment/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1/sellerv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (h *App) payoutSetup(ctx context.Context, s model.Store) (*pb.PaymentAccount, *pb.OnboardingTask, error) {
	account, err := h.paymentAccount(ctx, s.StoreID)
	if err != nil && apperr.KindOf(err) != apperr.KindNotFound {
		return nil, nil, err
	}
	task := model.StorePaymentTask(uitext.LocaleFrom(ctx), s, readPaymentAccount(ctx, h.log, s.StoreID, h.payments))
	return account, toOnboardingTasks(model.Onboarding{Tasks: []model.OnboardingTask{task}})[0], nil
}

func (h *App) GetMyPayoutStores(ctx context.Context, _ *connect.Request[pb.GetMyPayoutStoresRequest]) (*connect.Response[pb.GetMyPayoutStoresResponse], error) {
	p, err := h.caller.Account(ctx)
	if err != nil {
		return nil, err
	}
	stores, err := h.m.AccountStores(ctx, p.AccountID)
	if err != nil {
		return nil, err
	}
	out := &pb.GetMyPayoutStoresResponse{}
	for _, s := range stores {
		account, task, err := h.payoutSetup(ctx, s)
		if err != nil {
			return nil, err
		}
		out.Stores = append(out.Stores, &pb.PayoutStore{
			StoreId: s.StoreID.String(), StoreName: s.StoreName, Status: rpc.EnumToProto[pb.StoreStatus](s.Status),
			PaymentAccount: account, PaymentTask: task,
			StoreCode: strconv.FormatInt(s.StoreCode, 10), CreateTime: timestamppb.New(s.CreatedAt),
		})
	}
	return connect.NewResponse(out), nil
}

func (h *App) GetMyEarningsBalances(ctx context.Context, req *connect.Request[pb.GetMyEarningsBalancesRequest]) (*connect.Response[pb.GetMyEarningsBalancesResponse], error) {
	s, err := h.ownedStore(ctx, req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	got, err := h.payments.StoreBalances(ctx, s.StoreID)
	if err != nil {
		return nil, err
	}
	out := &pb.GetMyEarningsBalancesResponse{UnknownOrderCount: int32(min(got.UnknownOrders, math.MaxInt32))} //nolint:gosec // 已夾在 int32 範圍內
	for _, b := range got.Currencies {
		amounts := rpc.NewAmounts(b.Currency)
		balance := &pb.EarningsBalance{
			ProcessingAmount: amounts.Of(b.Processing), PendingAmount: amounts.Of(b.Pending),
			HeldAmount: amounts.Of(b.Held), OwedBackAmount: amounts.Of(b.OwedBack),
		}
		for _, part := range b.PendingBy {
			balance.PendingAmounts = append(balance.PendingAmounts, &pb.PendingAmount{
				HoldReason: rpc.EnumToProto[paymentpb.EarningsHoldReason](part.Reason), Amount: amounts.Of(part.Amount),
			})
		}
		if err := amounts.Err(); err != nil {
			return nil, err
		}
		out.Balances = append(out.Balances, balance)
	}
	return connect.NewResponse(out), nil
}

func (h *App) GetMyEarningsSummary(ctx context.Context, req *connect.Request[pb.GetMyEarningsSummaryRequest]) (*connect.Response[pb.GetMyEarningsSummaryResponse], error) {
	s, err := h.ownedStore(ctx, req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	got, err := h.payments.EarningsSummary(ctx, s.StoreID, payment.EarningsMonth{Year: int(req.Msg.GetYear()), Month: time.Month(req.Msg.GetMonth())})
	if err != nil {
		return nil, err
	}
	out := &pb.GetMyEarningsSummaryResponse{}
	for _, c := range got {
		amounts := rpc.NewAmounts(c.Currency)
		summary := &pb.EarningsSummary{
			OrderPaymentAmount: amounts.Of(c.OrderPayments), FeeAmount: amounts.Of(c.Fees), RefundAmount: amounts.Of(c.Refunds),
			DisputeAmount: amounts.Of(c.Disputes), PlatformCoveredAmount: amounts.Of(c.PlatformCovered),
			NetAmount: amounts.Of(c.Net), TransferredAmount: amounts.Of(c.Transferred),
		}
		if err := amounts.Err(); err != nil {
			return nil, err
		}
		out.Summaries = append(out.Summaries, summary)
	}
	return connect.NewResponse(out), nil
}

func (h *App) ListMyEarningsEntries(ctx context.Context, req *connect.Request[pb.ListMyEarningsEntriesRequest]) (*connect.Response[pb.ListMyEarningsEntriesResponse], error) {
	s, err := h.ownedStore(ctx, req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	scope := rpc.PageScope(sellerv1connect.SellerAppServiceListMyEarningsEntriesProcedure, s.StoreID)
	after, err := rpc.ValidCursor[payment.TimeCursor[ids.EarningsEntryID]](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.payments.EarningsEntries(ctx, s.StoreID, req.Msg.GetPageSize(), after)
	if err != nil {
		return nil, err
	}
	out := &pb.ListMyEarningsEntriesResponse{}
	for _, e := range page.Entries {
		amounts := rpc.NewAmounts(e.Currency)
		entry := &pb.EarningsEntry{
			Id: e.ID.String(), Source: rpc.EnumToProto[paymentpb.EarningsEntrySource](e.Source),
			Kind: rpc.EnumToProto[paymentpb.EarningsEntryKind](e.Kind), OrderNo: e.OrderNo,
			GrossAmount: amounts.Of(e.Gross), FeeAmount: amounts.Of(e.Fee), NetAmount: amounts.Of(e.Net),
			RecordTime: timestamppb.New(e.RecordedAt),
		}
		if err := amounts.Err(); err != nil {
			return nil, err
		}
		if e.Source == payment.EarningsSourceCapture {
			if entry.OrderAmount, err = amountIn(e.OrderCurrency, e.OrderAmount); err != nil {
				return nil, err
			}
		}
		out.Entries = append(out.Entries, entry)
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, *page.Next)
	}
	return connect.NewResponse(out), nil
}

func amountIn(currency string, minor int64) (*moneypb.Money, error) {
	amounts := rpc.NewAmounts(currency)
	out := amounts.Of(minor)
	return out, amounts.Err()
}

func (h *App) ListMyPayoutTransfers(ctx context.Context, req *connect.Request[pb.ListMyPayoutTransfersRequest]) (*connect.Response[pb.ListMyPayoutTransfersResponse], error) {
	s, err := h.ownedStore(ctx, req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	scope := rpc.PageScope(sellerv1connect.SellerAppServiceListMyPayoutTransfersProcedure, s.StoreID)
	after, err := rpc.ValidCursor[payment.TimeCursor[uuid.UUID]](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.payments.PayoutTransfers(ctx, s.StoreID, req.Msg.GetPageSize(), after)
	if err != nil {
		return nil, err
	}
	out := &pb.ListMyPayoutTransfersResponse{}
	for _, t := range page.Transfers {
		amount, err := amountIn(t.Currency, t.Amount)
		if err != nil {
			return nil, err
		}
		transfer := &pb.PayoutTransfer{
			Id: t.ID.String(), Kind: rpc.EnumToProto[paymentpb.PayoutTransferKind](t.Kind), OrderNo: t.OrderNo,
			Amount: amount, TransferTime: timestamppb.New(t.At),
		}
		if t.SentOn != nil {
			transfer.SentDate = rpc.ProtoDate(*t.SentOn)
		}
		out.Transfers = append(out.Transfers, transfer)
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, *page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *App) CreatePayoutViewSession(ctx context.Context, req *connect.Request[pb.CreatePayoutViewSessionRequest]) (*connect.Response[pb.CreatePayoutViewSessionResponse], error) {
	s, err := h.ownedStore(ctx, req.Msg.GetStoreId())
	if err != nil {
		return nil, err
	}
	session, err := h.payments.CreatePayoutViewSession(ctx, s.StoreID, embeddedRuntimes(req.Msg.GetEmbeddedRuntimes()))
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.CreatePayoutViewSessionResponse{Provider: &pb.CreatePayoutViewSessionResponse_Stripe{
		Stripe: &pb.StripePayoutView{ClientSecret: session.ClientSecret, PublishableKey: session.PublishableKey},
	}}), nil
}
