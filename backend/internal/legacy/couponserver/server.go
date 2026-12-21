package couponserver

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"uuid"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/legacy/gen/coupon"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/coupon/couponconnect"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

const (
	codeOK            = 0
	codeInvalidParam  = 400
	codeNotClaimed    = 7011
	codeInvalidStatus = 7009
	codeReserveFailed = 7008
)

var compensationEndAt = time.Date(2099, 12, 31, 23, 59, 59, 0, time.UTC)

type StoreCurrencies interface {
	StoreCurrency(ctx context.Context, storeID int64) (string, error)
}

type Server struct {
	couponconnect.UnimplementedCouponServiceHandler
	coupon   *coupon.Module
	stores   StoreCurrencies
	log      *slog.Logger
	sentence ReasonSentence
}

var _ couponconnect.CouponServiceHandler = (*Server)(nil)

func New(m *coupon.Module, stores StoreCurrencies, log *slog.Logger, sentence ReasonSentence) *Server {
	if m == nil || stores == nil || sentence == nil {
		panic("couponserver: missing dependency")
	}
	if log == nil {
		log = slog.Default()
	}
	return &Server{coupon: m, stores: stores, log: log, sentence: sentence}
}

func parseTemplate(s string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(s))
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("template_id 不是有效的活動 id：%q", s)
	}
	return id, nil
}

func parsePositive(field, s string) (int64, error) {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s 必須是正整數：%q", field, s)
	}
	return n, nil
}

func (s *Server) ValidateCoupon(ctx context.Context, req *connect.Request[pb.ValidateCouponRequest]) (*connect.Response[pb.ValidateCouponResponse], error) {
	m := req.Msg
	reply := func(code int32, msg string, data *pb.CouponValidateResult) (*connect.Response[pb.ValidateCouponResponse], error) {
		return connect.NewResponse(&pb.ValidateCouponResponse{Code: code, Message: msg, Data: data}), nil
	}
	campaignID, err := parseTemplate(m.GetTemplateId())
	if err != nil {
		return reply(codeInvalidParam, s.userMessage(ctx, err), nil)
	}
	storeID, err := parsePositive("store_id", m.GetStoreId())
	if err != nil {
		return reply(codeInvalidParam, s.userMessage(ctx, err), nil)
	}
	amount, err := parsePositive("order_amount", m.GetOrderAmount())
	if err != nil {
		return reply(codeInvalidParam, s.userMessage(ctx, err), nil)
	}
	v, err := s.coupon.VoucherForCampaign(ctx, m.GetBuyerId(), campaignID)
	if err != nil {
		return s.validateFailure(ctx, err, reply)
	}
	currency, err := s.stores.StoreCurrency(ctx, storeID)
	if err != nil {
		return s.validateFailure(ctx, err, reply)
	}
	res, err := s.coupon.Quote(ctx, coupon.LockInput{
		VoucherID:     v.ID,
		BuyerID:       m.GetBuyerId(),
		OrderCurrency: currency,
		Orders:        []coupon.OrderShare{{StoreID: storeID, Amount: amount}},
	})
	if err != nil {
		return s.validateFailure(ctx, err, reply)
	}
	return reply(codeOK, "success", &pb.CouponValidateResult{
		Valid:          true,
		DiscountAmount: strconv.FormatInt(res.Discount, 10),
		TemplateId:     campaignID.String(),
	})
}

func (s *Server) validateFailure(ctx context.Context, err error, reply func(int32, string, *pb.CouponValidateResult) (*connect.Response[pb.ValidateCouponResponse], error)) (*connect.Response[pb.ValidateCouponResponse], error) {
	if coupon.ReasonOf(err) == coupon.ReasonVoucherNotFound {
		return reply(codeNotClaimed, "此優惠券尚未領取", nil)
	}
	switch apperr.KindOf(err) {
	case apperr.KindInvalidInput:
		return reply(codeInvalidParam, s.userMessage(ctx, err), nil)
	case apperr.KindNotFound, apperr.KindFailedPrecondition:
		return reply(codeOK, "success", &pb.CouponValidateResult{Valid: false, Description: s.userMessage(ctx, err)})
	case apperr.KindInternal, apperr.KindVersionConflict, apperr.KindAlreadyExists, apperr.KindUnauthenticated,
		apperr.KindPermissionDenied, apperr.KindUnavailable, apperr.KindResourceExhausted:
		return nil, connectError(err)
	default:
		return nil, connectError(err)
	}
}

func (s *Server) ReserveCoupon(ctx context.Context, req *connect.Request[pb.ReserveCouponRequest]) (*connect.Response[pb.ReserveCouponResponse], error) {
	m := req.Msg
	invalid := func(err error) (*connect.Response[pb.ReserveCouponResponse], error) {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	campaignID, err := parseTemplate(m.GetTemplateId())
	if err != nil {
		return invalid(err)
	}
	storeID, err := parsePositive("store_id", m.GetStoreId())
	if err != nil {
		return invalid(err)
	}
	amount, err := parsePositive("order_amount", m.GetOrderAmount())
	if err != nil {
		return invalid(err)
	}
	fail := func(code int32, msg string) (*connect.Response[pb.ReserveCouponResponse], error) {
		return connect.NewResponse(&pb.ReserveCouponResponse{Code: code, Message: msg}), nil
	}
	v, err := s.coupon.VoucherForCampaign(ctx, m.GetBuyerId(), campaignID)
	if err == nil {
		var currency string
		if currency, err = s.stores.StoreCurrency(ctx, storeID); err == nil {
			var res coupon.LockResult
			res, err = s.coupon.Lock(ctx, coupon.LockInput{
				VoucherID:     v.ID,
				BuyerID:       m.GetBuyerId(),
				LockKey:       m.GetOrderNo(),
				OrderCurrency: currency,
				Orders:        []coupon.OrderShare{{OrderNo: m.GetOrderNo(), StoreID: storeID, Amount: amount}},
			})
			if err == nil {
				return connect.NewResponse(&pb.ReserveCouponResponse{Code: codeOK, Message: "success", Success: true, InstanceId: res.Voucher.ID.String()}), nil
			}
		}
	}
	if coupon.ReasonOf(err) == coupon.ReasonVoucherNotFound {
		return fail(codeNotClaimed, "此優惠券尚未領取")
	}
	switch apperr.KindOf(err) {
	case apperr.KindInvalidInput:
		return invalid(err)
	case apperr.KindNotFound, apperr.KindFailedPrecondition:
		return fail(codeReserveFailed, s.userMessage(ctx, err))
	case apperr.KindInternal, apperr.KindVersionConflict, apperr.KindAlreadyExists, apperr.KindUnauthenticated,
		apperr.KindPermissionDenied, apperr.KindUnavailable, apperr.KindResourceExhausted:
		return nil, connectError(err)
	default:
		return nil, connectError(err)
	}
}

func (s *Server) ConsumeCoupon(ctx context.Context, req *connect.Request[pb.ConsumeCouponRequest]) (*connect.Response[pb.ConsumeCouponResponse], error) {
	_, err := s.coupon.Redeem(ctx, req.Msg.GetOrderNo())
	switch {
	case err == nil:
		return connect.NewResponse(&pb.ConsumeCouponResponse{Code: codeOK, Message: "success", Success: true}), nil
	case apperr.KindOf(err) == apperr.KindInvalidInput:
		return connect.NewResponse(&pb.ConsumeCouponResponse{Code: codeInvalidParam, Message: s.userMessage(ctx, err)}), nil
	case coupon.ReasonOf(err) == coupon.ReasonNoVoucherForOrder:
		return connect.NewResponse(&pb.ConsumeCouponResponse{Code: codeInvalidStatus, Message: "消耗失敗"}), nil
	default:
		return nil, connectError(err)
	}
}

func (s *Server) ReleaseCoupon(ctx context.Context, req *connect.Request[pb.ReleaseCouponRequest]) (*connect.Response[pb.ReleaseCouponResponse], error) {
	_, err := s.coupon.Release(ctx, req.Msg.GetOrderNo())
	switch {
	case err == nil:
		return connect.NewResponse(&pb.ReleaseCouponResponse{Code: codeOK, Message: "success", Success: true}), nil
	case apperr.KindOf(err) == apperr.KindInvalidInput:
		return connect.NewResponse(&pb.ReleaseCouponResponse{Code: codeInvalidParam, Message: s.userMessage(ctx, err)}), nil
	default:
		return nil, connectError(err)
	}
}

func (s *Server) GrantSellerCompensationCoupon(ctx context.Context, req *connect.Request[pb.GrantSellerCompensationCouponRequest]) (*connect.Response[pb.GrantSellerCompensationCouponResponse], error) {
	m := req.Msg
	bad := func(msg string) (*connect.Response[pb.GrantSellerCompensationCouponResponse], error) {
		return connect.NewResponse(&pb.GrantSellerCompensationCouponResponse{Code: codeInvalidParam, Message: msg}), nil
	}
	storeID, err := parsePositive("store_id", m.GetStoreId())
	if err != nil {
		return bad(s.userMessage(ctx, err))
	}
	buyerID, err := parsePositive("buyer_id", m.GetBuyerId())
	if err != nil {
		return bad(s.userMessage(ctx, err))
	}
	amount, err := parsePositive("amount", m.GetAmount())
	if err != nil {
		return bad(s.userMessage(ctx, err))
	}
	minOrder, err := parsePositive("min_order_amount", m.GetMinOrderAmount())
	if err != nil {
		return bad(s.userMessage(ctx, err))
	}
	sourceID := strings.TrimSpace(m.GetSourceId())
	if sourceID == "" {
		return bad("source_id 必填")
	}
	res, err := s.coupon.IssueCompensation(ctx, coupon.CompensationInput{
		SourceType: coupon.SourceAftersalesCase, SourceID: sourceID, BuyerID: buyerID, StoreID: storeID,
		Amount: amount, MinOrderAmount: minOrder, EndAt: compensationEndAt,
		Title:  strings.TrimSpace("售後補償券 " + m.GetRefCaseNo()),
		Issuer: coupon.Issuer{StoreID: storeID},
	})
	if err != nil {
		if apperr.KindOf(err) == apperr.KindInvalidInput || coupon.ReasonOf(err) == coupon.ReasonStoreNotPublic {
			return bad(s.userMessage(ctx, err))
		}
		return nil, connectError(err)
	}
	return connect.NewResponse(&pb.GrantSellerCompensationCouponResponse{
		Code: codeOK, Message: "success",
		Data: &pb.SellerCompensationCouponData{
			TemplateId:     res.Campaign.ID.String(),
			Amount:         strconv.FormatInt(res.Campaign.DiscountAmount, 10),
			MinOrderAmount: strconv.FormatInt(res.Campaign.ThresholdAmount, 10),
		},
	}), nil
}
