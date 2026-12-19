package paymentserver

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/legacy/gen/payment"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/payment/paymentconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/legacyamount"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

const (
	codeSuccess             = 0
	codeInvalidInput        = 400
	codeNotFound            = 404
	codeFailedPrecondition  = 428
	codeTransactionNotFound = 8015
)

const (
	grantOutcomeGranted   = "GRANTED"
	autoRefundKeyPrefix   = "AUTO:"
	successMessage        = "成功"
	closedMessage         = "關閉成功"
	nothingToCloseMessage = "無需關閉"
	isoSecondLayout       = "2006-01-02T15:04:05Z"
)

const (
	paymentStatusInit      = "0"
	paymentStatusPaid      = "1"
	paymentStatusFailed    = "2"
	paymentStatusClosed    = "5"
	refundStatusRequested  = "0"
	refundStatusProcessing = "1"
	refundStatusSucceeded  = "2"
	refundStatusFailed     = "3"
)

type Payments interface {
	ReleaseOrderSettlement(ctx context.Context, orderNo string) (payment.SettlementRelease, error)
	CreatePaymentRefund(ctx context.Context, in payment.RefundRequest) (payment.PaymentRefund, error)
	RefundByRequestKey(ctx context.Context, requestKey string) (payment.PaymentRefund, error)
	RefundsByRequestKeys(ctx context.Context, requestKeys []string) ([]payment.PaymentRefund, error)
	LatestRefundsByOrderNos(ctx context.Context, orderNos []string) ([]payment.PaymentRefund, error)
	PaymentByOrderNo(ctx context.Context, orderNo string) (payment.OrderPayment, error)
	PaymentsByOrderNos(ctx context.Context, orderNos []string) ([]payment.OrderPayment, error)
	CloseOrderPayment(ctx context.Context, orderNo string) (bool, error)
}

var _ Payments = (*payment.Module)(nil)

type Server struct {
	paymentconnect.UnimplementedPaymentServiceHandler
	payments Payments
	log      *slog.Logger
}

var _ paymentconnect.PaymentServiceHandler = (*Server)(nil)

func New(payments Payments) *Server {
	if payments == nil {
		panic("paymentserver: missing dependency")
	}
	return &Server{payments: payments, log: slog.Default()}
}

func (s *Server) logger() *slog.Logger {
	if s.log != nil {
		return s.log
	}
	return slog.Default()
}

func businessCode(err error) (code int32, ok bool) {
	switch apperr.KindOf(err) {
	case apperr.KindNotFound:
		return codeNotFound, true
	case apperr.KindInvalidInput:
		return codeInvalidInput, true
	case apperr.KindFailedPrecondition:
		return codeFailedPrecondition, true
	case apperr.KindInternal, apperr.KindVersionConflict, apperr.KindAlreadyExists, apperr.KindUnauthenticated,
		apperr.KindPermissionDenied, apperr.KindUnavailable, apperr.KindResourceExhausted:
		return 0, false
	default:
		return 0, false
	}
}

func millis(t time.Time) string { return strconv.FormatInt(t.UnixMilli(), 10) }

func paymentStatus(s payment.PaymentStatus) (string, error) {
	switch s {
	case payment.PaymentCreating, payment.PaymentAwaitingPayment, payment.PaymentProcessing:
		return paymentStatusInit, nil
	case payment.PaymentSucceeded:
		return paymentStatusPaid, nil
	case payment.PaymentCreateFailed:
		return paymentStatusFailed, nil
	case payment.PaymentCanceled:
		return paymentStatusClosed, nil
	case payment.PaymentAnomaly:
		return "", fmt.Errorf("paymentserver：付款 ANOMALY，結果待人工核對")
	}
	return "", fmt.Errorf("paymentserver：不認得的付款狀態 %q", s)
}

func refundStatus(s payment.PaymentRefundStatus) (string, error) {
	switch s {
	case payment.RefundPending:
		return refundStatusRequested, nil
	case payment.RefundRefunding, payment.RefundAnomaly:
		return refundStatusProcessing, nil
	case payment.RefundSucceeded:
		return refundStatusSucceeded, nil
	case payment.RefundFailed:
		return refundStatusFailed, nil
	}
	return "", fmt.Errorf("paymentserver：不認得的退款狀態 %q", s)
}

func (s *Server) wholeUnits(ctx context.Context, currency string) error {
	return legacyamount.Check(ctx, s.logger(), currency)
}

func (s *Server) formatAmount(ctx context.Context, currency string, minor int64) (string, error) {
	return legacyamount.Format(ctx, s.logger(), currency, minor)
}

func (s *Server) parseAmount(ctx context.Context, currency, raw string) (amount int64, problem string, err error) {
	return legacyamount.Parse(ctx, s.logger(), currency, raw)
}

func (s *Server) orderCurrency(ctx context.Context, orderNo string) (string, error) {
	p, err := s.payments.PaymentByOrderNo(ctx, orderNo)
	if err != nil {
		return "", err
	}
	return p.Order.Currency, nil
}

func (s *Server) GrantPayment(ctx context.Context, req *connect.Request[pb.GrantPaymentRequest]) (*connect.Response[pb.GrantPaymentResponse], error) {
	orderNo := strings.TrimSpace(req.Msg.GetOrderNo())
	if orderNo == "" {
		return connect.NewResponse(&pb.GrantPaymentResponse{Code: codeInvalidInput, Message: "order_no 必填"}), nil
	}
	currency, err := s.orderCurrency(ctx, orderNo)
	if err == nil {
		err = s.wholeUnits(ctx, currency)
	}
	if err != nil {
		return s.grantFailure(err)
	}
	tr, err := s.payments.ReleaseOrderSettlement(ctx, orderNo)
	if err != nil {
		return s.grantFailure(err)
	}
	amount, err := s.formatAmount(ctx, tr.Currency, tr.Amount)
	if err != nil {
		return nil, connectError(err)
	}
	return connect.NewResponse(&pb.GrantPaymentResponse{
		Code: codeSuccess, Message: successMessage, GrantOutcome: grantOutcomeGranted,
		Data: &pb.GrantPaymentResult{
			TradeNo: orderNo, OrderId: orderNo, Amount: amount, GrantedAt: millis(tr.ReleasedAt),
		},
	}), nil
}

func (s *Server) grantFailure(err error) (*connect.Response[pb.GrantPaymentResponse], error) {
	if code, ok := businessCode(err); ok && code != codeFailedPrecondition {
		return connect.NewResponse(&pb.GrantPaymentResponse{Code: code, Message: err.Error()}), nil
	}
	return nil, connectError(err)
}

func (s *Server) CreateRefund(ctx context.Context, req *connect.Request[pb.CreateRefundRequest]) (*connect.Response[pb.CreateRefundResponse], error) {
	m := req.Msg
	key := strings.TrimSpace(m.GetRefundNo())
	if key == "" {
		return connect.NewResponse(&pb.CreateRefundResponse{Code: codeInvalidInput, Message: "refund_no（冪等鍵）必填"}), nil
	}
	orderNo := strings.TrimSpace(m.GetTradeNo())
	if orderNo == "" {
		return connect.NewResponse(&pb.CreateRefundResponse{Code: codeInvalidInput, Message: "trade_no 必填"}), nil
	}
	currency, err := s.orderCurrency(ctx, orderNo)
	if err != nil {
		return s.refundFailure(err)
	}
	amount, problem, err := s.parseAmount(ctx, currency, m.GetAmount())
	if err != nil {
		return s.refundFailure(err)
	}
	if problem != "" {
		return connect.NewResponse(&pb.CreateRefundResponse{Code: codeInvalidInput, Message: problem}), nil
	}
	r, err := s.payments.CreatePaymentRefund(ctx, payment.RefundRequest{
		OrderNo: orderNo, Amount: amount, RequestKey: key, Auto: strings.HasPrefix(key, autoRefundKeyPrefix),
	})
	if err != nil {
		return s.refundFailure(err)
	}
	detail, err := s.refundDetail(ctx, r)
	if err != nil {
		return nil, connectError(err)
	}
	detail.Reason = m.GetReason()
	return connect.NewResponse(&pb.CreateRefundResponse{Code: codeSuccess, Message: successMessage, Data: detail}), nil
}

func (s *Server) refundFailure(err error) (*connect.Response[pb.CreateRefundResponse], error) {
	if code, ok := businessCode(err); ok {
		return connect.NewResponse(&pb.CreateRefundResponse{Code: code, Message: err.Error()}), nil
	}
	return nil, connectError(err)
}

func (s *Server) refundDetail(ctx context.Context, r payment.PaymentRefund) (*pb.RefundDetail, error) {
	status, err := refundStatus(r.Status)
	if err != nil {
		return nil, err
	}
	amount, err := s.formatAmount(ctx, r.Currency, r.Amount)
	if err != nil {
		return nil, err
	}
	return &pb.RefundDetail{
		RefundNo: r.RequestKey, TradeNo: r.OrderNo, OrderId: r.OrderNo, Amount: amount, Status: status,
		ProviderStatus: string(r.Status), ProviderMessage: r.FailureReason, CreatedAt: millis(r.CreatedAt),
	}, nil
}

func (s *Server) GetRefund(ctx context.Context, req *connect.Request[pb.GetRefundRequest]) (*connect.Response[pb.GetRefundResponse], error) {
	key := strings.TrimSpace(req.Msg.GetRefundNo())
	if key == "" {
		return connect.NewResponse(&pb.GetRefundResponse{Code: codeInvalidInput, Message: "refund_no 必填"}), nil
	}
	r, err := s.payments.RefundByRequestKey(ctx, key)
	if err != nil {
		if code, ok := businessCode(err); ok {
			return connect.NewResponse(&pb.GetRefundResponse{Code: code, Message: err.Error()}), nil
		}
		return nil, connectError(err)
	}
	detail, err := s.refundDetail(ctx, r)
	if err != nil {
		return nil, connectError(err)
	}
	return connect.NewResponse(&pb.GetRefundResponse{Code: codeSuccess, Message: successMessage, Data: detail}), nil
}

func (s *Server) BatchGetRefundProviderStatusByCaseIds(ctx context.Context, req *connect.Request[pb.BatchGetRefundProviderStatusByCaseIdsRequest]) (*connect.Response[pb.BatchGetRefundProviderStatusResponse], error) {
	rows, err := s.payments.RefundsByRequestKeys(ctx, req.Msg.GetCaseIds())
	if err != nil {
		return refundStatusFailure(err)
	}
	entries := make(map[string]*pb.ProviderStatusEntry, len(rows))
	for _, r := range rows {
		if _, dup := entries[r.RequestKey]; dup {
			return nil, connectError(apperr.FailedPrecondition("同一個案件編號對到多筆付款的退款"))
		}
		entries[r.RequestKey] = &pb.ProviderStatusEntry{ProviderStatus: string(r.Status), ProviderMessage: r.FailureReason}
	}
	return connect.NewResponse(&pb.BatchGetRefundProviderStatusResponse{Code: codeSuccess, Message: successMessage, Entries: entries}), nil
}

func (s *Server) BatchGetRefundProviderStatusByOrderIds(ctx context.Context, req *connect.Request[pb.BatchGetRefundProviderStatusByOrderIdsRequest]) (*connect.Response[pb.BatchGetRefundProviderStatusResponse], error) {
	rows, err := s.payments.LatestRefundsByOrderNos(ctx, req.Msg.GetOrderIds())
	if err != nil {
		return refundStatusFailure(err)
	}
	entries := make(map[string]*pb.ProviderStatusEntry, len(rows))
	for _, r := range rows {
		entries[r.OrderNo] = &pb.ProviderStatusEntry{ProviderStatus: string(r.Status), ProviderMessage: r.FailureReason}
	}
	return connect.NewResponse(&pb.BatchGetRefundProviderStatusResponse{Code: codeSuccess, Message: successMessage, Entries: entries}), nil
}

func refundStatusFailure(err error) (*connect.Response[pb.BatchGetRefundProviderStatusResponse], error) {
	if code, ok := businessCode(err); ok {
		return connect.NewResponse(&pb.BatchGetRefundProviderStatusResponse{Code: code, Message: err.Error()}), nil
	}
	return nil, connectError(err)
}

func (s *Server) BatchGetProviderStatusByOrderIds(ctx context.Context, req *connect.Request[pb.BatchGetProviderStatusByOrderIdsRequest]) (*connect.Response[pb.BatchGetProviderStatusByOrderIdsResponse], error) {
	rows, err := s.payments.PaymentsByOrderNos(ctx, req.Msg.GetOrderIds())
	if err != nil {
		if code, ok := businessCode(err); ok {
			return connect.NewResponse(&pb.BatchGetProviderStatusByOrderIdsResponse{Code: code, Message: err.Error()}), nil
		}
		return nil, connectError(err)
	}
	entries := make(map[string]*pb.ProviderStatusEntry, len(rows))
	for _, p := range rows {
		entries[p.Order.OrderNo] = &pb.ProviderStatusEntry{ProviderStatus: string(p.Status), ProviderMessage: p.LastError}
	}
	return connect.NewResponse(&pb.BatchGetProviderStatusByOrderIdsResponse{Code: codeSuccess, Message: successMessage, Entries: entries}), nil
}

func (s *Server) GetActivePaymentStatusByOrderNo(ctx context.Context, req *connect.Request[pb.GetActivePaymentStatusByOrderNoRequest]) (*connect.Response[pb.GetActivePaymentStatusByOrderNoResponse], error) {
	orderNo := strings.TrimSpace(req.Msg.GetOrderNo())
	if orderNo == "" {
		return connect.NewResponse(&pb.GetActivePaymentStatusByOrderNoResponse{Code: codeInvalidInput, Message: "order_no 必填"}), nil
	}
	p, err := s.payments.PaymentByOrderNo(ctx, orderNo)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return connect.NewResponse(&pb.GetActivePaymentStatusByOrderNoResponse{Code: codeSuccess, Message: successMessage}), nil
	}
	if err != nil {
		return nil, connectError(err)
	}
	status, err := paymentStatus(p.Status)
	if err != nil {
		return nil, connectError(apperr.FailedPrecondition(err.Error()))
	}
	detail, err := s.paymentDetail(ctx, p, status)
	if err != nil {
		return nil, connectError(err)
	}
	return connect.NewResponse(&pb.GetActivePaymentStatusByOrderNoResponse{Code: codeSuccess, Message: successMessage, Data: detail}), nil
}

func (s *Server) paymentDetail(ctx context.Context, p payment.OrderPayment, status string) (*pb.PaymentDetail, error) {
	amount, err := s.formatAmount(ctx, p.Order.Currency, p.Order.Amount)
	if err != nil {
		return nil, err
	}
	d := &pb.PaymentDetail{
		TradeNo: p.Order.OrderNo, OrderId: p.Order.OrderNo, BuyerId: strconv.FormatInt(p.BuyerID, 10), Amount: amount,
		Status: status, ProviderStatus: string(p.Status), ProviderMessage: p.LastError, CreatedAt: millis(p.CreatedAt),
	}
	if p.PaidAt != nil {
		d.PayTime = millis(*p.PaidAt)
	}
	return d, nil
}

func (s *Server) ClosePaymentByOrderNo(ctx context.Context, req *connect.Request[pb.ClosePaymentByOrderNoRequest]) (*connect.Response[pb.ClosePaymentByOrderNoResponse], error) {
	orderNo := strings.TrimSpace(req.Msg.GetOrderNo())
	if orderNo == "" {
		return connect.NewResponse(&pb.ClosePaymentByOrderNoResponse{Code: codeInvalidInput, Message: "order_no 必填"}), nil
	}
	queued, err := s.payments.CloseOrderPayment(ctx, orderNo)
	if err != nil {
		return nil, connectError(err)
	}
	msg := nothingToCloseMessage
	if queued {
		msg = closedMessage
	}
	return connect.NewResponse(&pb.ClosePaymentByOrderNoResponse{Code: codeSuccess, Message: msg}), nil
}
