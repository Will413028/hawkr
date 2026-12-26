//go:build integration

package app

import (
	"context"
	"log/slog"
	"testing"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var refundCaps = []delegation.Capability{delegation.CapabilityOrdersRead, delegation.CapabilityOrdersRefund}

const delegateCancelReason = "店家來電要求取消"

func cancelMessage(orderNo string) *pb.CancelSellerOrderRequest {
	return &pb.CancelSellerOrderRequest{OrderNo: orderNo, Remark: delegateCancelReason, RequestId: uuid.New().String()}
}

func newDelegatedCancellation(t *testing.T) *delegatedShipping {
	t.Helper()
	s := newDelegatedShipping(t)
	queue, err := jobs.NewInsertOnly(s.d)
	s.must(err)
	log := slog.New(slog.DiscardHandler)
	coupons := newCoupon(s.d, queue, s.modules.sellers, s.modules.buyers, s.modules.bus)
	subscribeNotification(s.modules.bus, newNotification(s.d, s.modules.accounts, s.modules.buyers, s.modules.sellers, coupons, moderation.NewCaseReader(s.d), queue, newInbox(s.d, queue, log), notificationProviders{
		push: fcm.NewFakeSender(fcm.NewFake(log)), mail: resend.NewFakeSender(resend.NewFake(log)), suppression: notification.SuppressionKeys{Current: []byte(devSuppressionKey)},
	}, rpc.Images{}, log))
	return s
}

func (s *delegatedShipping) cancel(session uuid.UUID, msg *pb.CancelSellerOrderRequest) (*pb.CancelSellerOrderResponse, error) {
	req := connect.NewRequest(msg)
	if session != (uuid.UUID{}) {
		req.Header().Set(adminPrincipalHeader, "1")
		req.Header().Set(httpdelegation.DelegationSessionHeader, session.String())
	}
	res, err := s.client.CancelSellerOrder(context.Background(), req)
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func (s *delegatedShipping) cancelRows(result string) int {
	s.t.Helper()
	return s.count("delegation.admin_operation_audit_logs WHERE action = 'ORDER_CANCEL' AND capability = 'ORDERS_REFUND' AND result = $1", result)
}

func (s *delegatedShipping) ownerNotices() int {
	s.t.Helper()
	return s.count("notification.intents WHERE type = 'order_cancelled_by_delegate_seller'")
}

func (s *delegatedShipping) refundJobs() int {
	s.t.Helper()
	return s.count("river.river_job WHERE kind = 'ordering.submit_refund'")
}

func (s *delegatedShipping) refusedCancel(session uuid.UUID, orderNo string, code connect.Code) {
	s.t.Helper()
	_, err := s.cancel(session, cancelMessage(orderNo))
	if connect.CodeOf(err) != code {
		s.t.Fatalf("err = %v, want %s", err, code)
	}
	if got := s.orderStatus(orderNo); got != "PAID" || s.refundJobs() != 0 || s.ownerNotices() != 0 {
		s.t.Fatalf("a refused cancellation left the order %s, refunds %d, notices %d", got, s.refundJobs(), s.ownerNotices())
	}
}

func TestDelegatedCancelRefundsAndNotifiesOnceAndLeavesOneAuditRow(t *testing.T) {
	s := newDelegatedCancellation(t)
	orderNo := s.paidOrder()
	session := s.session(s.storeID, refundCaps...)
	msg := cancelMessage(orderNo)
	first, err := s.cancel(session, msg)
	s.must(err)
	again, err := s.cancel(session, msg)
	s.must(err)
	if !proto.Equal(first, again) || s.orderStatus(orderNo) != "CANCELLED" {
		t.Fatalf("replay = %v, first = %v", again, first)
	}
	if n := s.count("ordering.cancellations c JOIN ordering.orders o ON o.id = c.order_id WHERE o.order_no = $1", orderNo); n != 1 {
		t.Fatalf("cancellations = %d", n)
	}
	if s.refundJobs() != 1 || s.ownerNotices() != 1 {
		t.Fatalf("refund jobs %d, owner notices %d", s.refundJobs(), s.ownerNotices())
	}
	if s.cancelRows("SUCCEEDED") != 1 || s.cancelRows("REPLAYED") != 1 || s.cancelRows("FAILED") != 0 {
		t.Fatalf("audit rows: succeeded %d, replayed %d, failed %d", s.cancelRows("SUCCEEDED"), s.cancelRows("REPLAYED"), s.cancelRows("FAILED"))
	}
	if n := s.count("delegation.admin_operation_audit_logs l WHERE l.action = 'ORDER_CANCEL' AND l.resource_id = $1 AND l.result = 'SUCCEEDED' AND l.changed_fields::text LIKE '%' || $2 || '%' AND to_jsonb(l)::text NOT LIKE '%0912345678%' AND to_jsonb(l)::text NOT LIKE '%收件人甲%' AND to_jsonb(l)::text NOT LIKE '%測試路%'", orderNo, delegateCancelReason); n != 1 {
		t.Fatalf("audit row with the reason and without recipient data = %d", n)
	}
	s.refusedAgain(session, orderNo)
}

func (s *delegatedShipping) refusedAgain(session uuid.UUID, orderNo string) {
	s.t.Helper()
	_, err := s.cancel(session, cancelMessage(orderNo))
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		s.t.Fatalf("a new request on a cancelled order = %v", err)
	}
	if s.refundJobs() != 1 || s.ownerNotices() != 1 || s.cancelRows("SUCCEEDED") != 1 || s.cancelRows("FAILED") != 1 {
		s.t.Fatalf("refunds %d, notices %d, succeeded %d, failed %d", s.refundJobs(), s.ownerNotices(), s.cancelRows("SUCCEEDED"), s.cancelRows("FAILED"))
	}
}

func TestOwnerCancelNotifiesNoOwnerAndLeavesNoDelegatedAuditRow(t *testing.T) {
	s := newDelegatedCancellation(t)
	orderNo := s.paidOrder()
	msg := cancelMessage(orderNo)
	first, err := s.cancel(uuid.UUID{}, msg)
	s.must(err)
	again, err := s.cancel(uuid.UUID{}, msg)
	s.must(err)
	if !proto.Equal(first, again) || s.orderStatus(orderNo) != "CANCELLED" || s.refundJobs() != 1 {
		t.Fatalf("first = %v, again = %v, refunds %d", first, again, s.refundJobs())
	}
	if n := s.count("delegation.admin_operation_audit_logs"); n != 0 || s.ownerNotices() != 0 {
		t.Fatalf("audit rows %d, owner notices %d", n, s.ownerNotices())
	}
	if _, err := s.cancel(uuid.UUID{}, cancelMessage(orderNo)); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("a new request on a cancelled order = %v", err)
	}
}

func TestDelegatedCancelRefusals(t *testing.T) {
	t.Run("store grant without the capability", func(t *testing.T) {
		s := newDelegatedCancellation(t)
		orderNo := s.paidOrder()
		session := s.session(s.storeID, delegation.CapabilityOrdersRead)
		s.refusedCancel(session, orderNo, connect.CodePermissionDenied)
		if s.cancelRows("FAILED") != 1 || s.cancelRows("SUCCEEDED") != 0 {
			t.Fatalf("failed %d, succeeded %d", s.cancelRows("FAILED"), s.cancelRows("SUCCEEDED"))
		}
	})
	t.Run("admin role without the permission", func(t *testing.T) {
		s := newDelegatedCancellation(t)
		orderNo := s.paidOrder()
		session := s.session(s.storeID, refundCaps...)
		s.exec(`DELETE FROM identity.admin_roles WHERE admin_id = $1`, s.admin)
		s.refusedCancel(session, orderNo, connect.CodePermissionDenied)
		if s.cancelRows("FAILED") != 1 {
			t.Fatalf("failed rows = %d", s.cancelRows("FAILED"))
		}
	})
	t.Run("another store's order", func(t *testing.T) {
		s := newDelegatedCancellation(t)
		orderNo := s.paidOrder()
		account := lifecycleAccount(t, s.ctx, s.modules.accounts, "other-seller")
		other, err := sellerfixture.ExposableStoreNamed(s.ctx, s.d, account, s.now, "別家店")
		s.must(err)
		session := s.session(other, refundCaps...)
		s.refusedCancel(session, orderNo, connect.CodeNotFound)
		if s.cancelRows("FAILED") != 1 || s.cancelRows("SUCCEEDED") != 0 {
			t.Fatalf("failed %d, succeeded %d", s.cancelRows("FAILED"), s.cancelRows("SUCCEEDED"))
		}
	})
	t.Run("ended session", func(t *testing.T) {
		s := newDelegatedCancellation(t)
		orderNo := s.paidOrder()
		session := s.session(s.storeID, refundCaps...)
		_, err := s.delegation.EndOwnDelegationSession(s.ctx, session, s.admin)
		s.must(err)
		_, err = s.cancel(session, cancelMessage(orderNo))
		if err == nil || s.orderStatus(orderNo) != "PAID" || s.cancelRows("SUCCEEDED") != 0 || s.refundJobs() != 0 {
			t.Fatalf("err = %v, status = %s", err, s.orderStatus(orderNo))
		}
	})
}
