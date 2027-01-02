//go:build integration

package app

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/proto"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

const delegateRefundReason = "店家來電要求退款"

func refundMessage(orderNo string, amount int64) *pb.RefundSellerOrderRequest {
	return &pb.RefundSellerOrderRequest{
		OrderNo: orderNo, Amount: &money.Money{CurrencyCode: "TWD", Units: amount}, Reason: delegateRefundReason, RequestId: uuid.New().String(),
	}
}

func (s *delegatedShipping) shippedOrder() string {
	s.t.Helper()
	orderNo := s.paidOrder()
	_, err := s.ship(ids.DelegationSessionID{}, shipMessage(orderNo))
	s.must(err)
	return orderNo
}

func (s *delegatedShipping) payable(orderNo string) int64 {
	s.t.Helper()
	var amount int64
	s.must(s.d.Pool().QueryRow(s.ctx, `SELECT payable_amount FROM ordering.orders WHERE order_no = $1`, orderNo).Scan(&amount))
	return amount
}

func (s *delegatedShipping) refund(session ids.DelegationSessionID, msg *pb.RefundSellerOrderRequest) (*pb.RefundSellerOrderResponse, error) {
	req := connect.NewRequest(msg)
	if !session.IsZero() {
		req.Header().Set(adminPrincipalHeader, "1")
		req.Header().Set(httpdelegation.DelegationSessionHeader, session.String())
	}
	res, err := s.client.RefundSellerOrder(context.Background(), req)
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func (s *delegatedShipping) refundRows(result string) int {
	s.t.Helper()
	return s.count("delegation.admin_operation_audit_logs WHERE action = 'ORDER_REFUND' AND capability = 'ORDERS_REFUND' AND result = $1", result)
}

func (s *delegatedShipping) refundNotices() int {
	s.t.Helper()
	return s.count("notification.intents WHERE type = 'order_refunded_by_delegate_seller'")
}

func (s *delegatedShipping) sellerRefunds() int {
	s.t.Helper()
	return s.count("ordering.seller_refunds")
}

func (s *delegatedShipping) refusedRefund(session ids.DelegationSessionID, msg *pb.RefundSellerOrderRequest, code connect.Code) {
	s.t.Helper()
	_, err := s.refund(session, msg)
	if connect.CodeOf(err) != code {
		s.t.Fatalf("err = %v, want %s", err, code)
	}
	if s.sellerRefunds() != 0 || s.refundJobs() != 0 || s.refundNotices() != 0 || s.refundRows("SUCCEEDED") != 0 {
		s.t.Fatalf("a refused refund left refunds %d, jobs %d, notices %d", s.sellerRefunds(), s.refundJobs(), s.refundNotices())
	}
}

func errorReasonOf(err error) string {
	var ce *connect.Error
	if !errors.As(err, &ce) {
		return ""
	}
	for _, d := range ce.Details() {
		v, derr := d.Value()
		if info, ok := v.(*errdetails.ErrorInfo); derr == nil && ok {
			return info.GetReason()
		}
	}
	return ""
}

func TestDelegatedRefundRefundsAndNotifiesOnceAndLeavesOneAuditRow(t *testing.T) {
	s := newDelegatedCancellation(t)
	orderNo := s.shippedOrder()
	session := s.session(s.storeID, refundCaps...)
	msg := refundMessage(orderNo, 1)
	first, err := s.refund(session, msg)
	s.must(err)
	again, err := s.refund(session, msg)
	s.must(err)
	if !proto.Equal(first, again) || first.GetSellerRefund().GetRefund() == nil {
		t.Fatalf("replay = %v, first = %v", again, first)
	}
	if s.sellerRefunds() != 1 || s.refundJobs() != 1 || s.refundNotices() != 1 {
		t.Fatalf("refunds %d, jobs %d, notices %d", s.sellerRefunds(), s.refundJobs(), s.refundNotices())
	}
	if s.refundRows("SUCCEEDED") != 1 || s.refundRows("REPLAYED") != 1 || s.refundRows("FAILED") != 0 {
		t.Fatalf("audit rows: succeeded %d, replayed %d, failed %d", s.refundRows("SUCCEEDED"), s.refundRows("REPLAYED"), s.refundRows("FAILED"))
	}
	if n := s.count("delegation.admin_operation_audit_logs l WHERE l.action = 'ORDER_REFUND' AND l.resource_id = $1 AND l.result = 'SUCCEEDED' AND l.changed_fields::text LIKE '%' || $2 || '%' AND l.changed_fields::text LIKE '%refund_amount%' AND to_jsonb(l)::text NOT LIKE '%0912345678%' AND to_jsonb(l)::text NOT LIKE '%收件人甲%' AND to_jsonb(l)::text NOT LIKE '%測試路%'", orderNo, delegateRefundReason); n != 1 {
		t.Fatalf("audit row with reason and amount and without recipient data = %d", n)
	}
	other := proto.CloneOf(msg)
	other.Amount.Units = 2
	_, err = s.refund(session, other)
	if connect.CodeOf(err) != connect.CodeInvalidArgument || errorReasonOf(err) != "IDEMPOTENCY_KEY_REUSED" {
		t.Fatalf("reused request_id = %v", err)
	}
	if s.sellerRefunds() != 1 || s.refundJobs() != 1 || s.refundNotices() != 1 || s.refundRows("SUCCEEDED") != 1 {
		t.Fatalf("after reuse: refunds %d, jobs %d, notices %d", s.sellerRefunds(), s.refundJobs(), s.refundNotices())
	}
}

func TestTwoDelegatedRefundsOnOneOrderGiveTwoNotices(t *testing.T) {
	s := newDelegatedCancellation(t)
	orderNo := s.shippedOrder()
	session := s.session(s.storeID, refundCaps...)
	for range 2 {
		_, err := s.refund(session, refundMessage(orderNo, 1))
		s.must(err)
	}
	if s.sellerRefunds() != 2 || s.refundNotices() != 2 || s.refundRows("SUCCEEDED") != 2 {
		t.Fatalf("refunds %d, notices %d, audit %d", s.sellerRefunds(), s.refundNotices(), s.refundRows("SUCCEEDED"))
	}
}

func TestOwnerRefundNotifiesNoOwnerAndLeavesNoDelegatedAuditRow(t *testing.T) {
	s := newDelegatedCancellation(t)
	orderNo := s.shippedOrder()
	msg := refundMessage(orderNo, 1)
	first, err := s.refund(ids.DelegationSessionID{}, msg)
	s.must(err)
	again, err := s.refund(ids.DelegationSessionID{}, msg)
	s.must(err)
	if !proto.Equal(first, again) || s.sellerRefunds() != 1 || s.refundJobs() != 1 {
		t.Fatalf("first = %v, again = %v, refunds %d", first, again, s.sellerRefunds())
	}
	if n := s.count("delegation.admin_operation_audit_logs"); n != 0 || s.refundNotices() != 0 {
		t.Fatalf("audit rows %d, owner notices %d", n, s.refundNotices())
	}
}

func TestDelegatedRefundRefusals(t *testing.T) {
	failedOnce := func(s *delegatedShipping) {
		s.t.Helper()
		if s.refundRows("FAILED") != 1 {
			s.t.Fatalf("failed rows = %d", s.refundRows("FAILED"))
		}
	}
	t.Run("over the refundable limit", func(t *testing.T) {
		s := newDelegatedCancellation(t)
		orderNo := s.shippedOrder()
		session := s.session(s.storeID, refundCaps...)
		s.refusedRefund(session, refundMessage(orderNo, s.payable(orderNo)+1), connect.CodeInvalidArgument)
		failedOnce(s)
	})
	t.Run("open after-sale case", func(t *testing.T) {
		s := newDelegatedCancellation(t)
		orderNo := s.shippedOrder()
		_, err := s.ordering.CreateReturnRequest(s.ctx, ordering.CreateReturnRequestInput{
			Owner: ordering.Owner{BuyerID: s.buyerID, AccountID: s.owner}, OrderNo: orderNo, Reason: ordering.ReturnReasonOther, RequestID: uuid.NewV4(),
		})
		s.must(err)
		session := s.session(s.storeID, refundCaps...)
		s.refusedRefund(session, refundMessage(orderNo, 1), connect.CodeFailedPrecondition)
		failedOnce(s)
	})
	t.Run("store grant without the capability", func(t *testing.T) {
		s := newDelegatedCancellation(t)
		orderNo := s.shippedOrder()
		session := s.session(s.storeID, delegation.CapabilityOrdersRead)
		s.refusedRefund(session, refundMessage(orderNo, 1), connect.CodePermissionDenied)
		failedOnce(s)
	})
	t.Run("admin role without the permission", func(t *testing.T) {
		s := newDelegatedCancellation(t)
		orderNo := s.shippedOrder()
		session := s.session(s.storeID, refundCaps...)
		s.exec(`DELETE FROM identity.admin_roles WHERE admin_id = $1`, s.admin)
		s.refusedRefund(session, refundMessage(orderNo, 1), connect.CodePermissionDenied)
		failedOnce(s)
	})
	t.Run("another store's order", func(t *testing.T) {
		s := newDelegatedCancellation(t)
		orderNo := s.shippedOrder()
		account := lifecycleAccount(t, s.ctx, s.modules.accounts, "other-seller")
		other, err := sellerfixture.ExposableStoreNamed(s.ctx, s.d, account, s.now, "別家店", shippingfixture.DefaultProfile(s.d, func() time.Time { return s.now }))
		s.must(err)
		session := s.session(other, refundCaps...)
		s.refusedRefund(session, refundMessage(orderNo, 1), connect.CodeNotFound)
		failedOnce(s)
	})
	t.Run("ended session", func(t *testing.T) {
		s := newDelegatedCancellation(t)
		orderNo := s.shippedOrder()
		session := s.session(s.storeID, refundCaps...)
		_, err := s.delegation.EndOwnDelegationSession(s.ctx, session, s.admin)
		s.must(err)
		_, err = s.refund(session, refundMessage(orderNo, 1))
		if err == nil || s.sellerRefunds() != 0 || s.refundJobs() != 0 || s.refundNotices() != 0 || s.refundRows("SUCCEEDED") != 0 {
			t.Fatalf("err = %v, refunds %d", err, s.sellerRefunds())
		}
	})
}
