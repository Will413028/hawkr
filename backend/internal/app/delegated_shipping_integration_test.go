//go:build integration

package app

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/ordering/v1/orderingv1connect"
	httpordering "github.com/Will413028/hawkr/backend/internal/httpapi/ordering"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

const adminPrincipalHeader = "X-Test-Admin"

type unusedReviews struct{ httpordering.ReviewStates }

type productCards = httpordering.ProductCards

type unusedProducts struct{ productCards }

type delegatedShipping struct {
	*quoteWorld
	delegation *delegation.Module
	admin      ids.AdminID
	owner      ids.AccountID
	client     orderingv1connect.OrderingAppServiceClient
}

func newDelegatedShipping(t *testing.T) *delegatedShipping {
	t.Helper()
	w := newQuoteWorld(t)
	log := slog.New(slog.DiscardHandler)
	m := w.modules.all.Delegation
	subscribeDelegation(w.modules.bus, m)
	st, err := w.sellers.Store(w.ctx, w.storeID)
	w.must(err)
	s := &delegatedShipping{quoteWorld: w, delegation: m, owner: st.AccountID}
	w.must(w.d.Pool().QueryRow(w.ctx, `INSERT INTO identity.admins (id, access_subject, email) VALUES (uuidv7(), 'shipper', 'shipper@example.com') RETURNING id`).Scan(&s.admin))
	_, err = w.modules.accounts.GrantAdminRole(w.ctx, identity.AdminRoleChangeInput{AdminID: s.admin, Role: adminperm.RoleOwner, Reason: "test", Source: identity.AdminRoleSourceCLI})
	w.must(err)

	images, err := rpc.NewImages("https://img.example")
	w.must(err)
	app, err := httpordering.NewApp(w.ordering, rpc.NewCaller(w.modules.buyers, w.sellers), w.sellers, images, w.modules.buyers, unusedProducts{}, m, unusedReviews{}, "pk_test_preview",
		time.Now, w.modules.all.Idempotency, log)
	w.must(err)
	interceptor, err := httpdelegation.NewInterceptor(m, log, httpordering.DelegatedDeclaration)
	w.must(err)
	path, handler := orderingv1connect.NewOrderingAppServiceHandler(app,
		connect.WithInterceptors(rpc.NewAccessInterceptor(map[string]rpc.Access{
			orderingv1connect.OrderingAppServiceShipOrderProcedure:         {Identities: rpc.CallerAccount | rpc.CallerStore, Seller: rpc.AtResolver(seller.CapOrderFulfill)},
			orderingv1connect.OrderingAppServiceRefundSellerOrderProcedure: {Identities: rpc.CallerAccount | rpc.CallerStore, Seller: rpc.AtResolver(seller.CapOrderContract)},
			orderingv1connect.OrderingAppServiceCancelSellerOrderProcedure: {Identities: rpc.CallerAccount | rpc.CallerStore, Seller: rpc.AtResolver(seller.CapOrderContract)},
		}), rpc.NewInterceptor(log, httpordering.DelegatedDeclaration.Procedures()...), interceptor))
	mux := http.NewServeMux()
	mux.Handle(path, handler)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		p := identity.Principal{Kind: identity.PrincipalAccount, AccountID: s.owner}
		if r.Header.Get(adminPrincipalHeader) != "" {
			p = identity.Principal{Kind: identity.PrincipalAdmin, AdminID: s.admin}
		}
		mux.ServeHTTP(rw, r.WithContext(rpc.WithPrincipal(r.Context(), p)))
	}))
	t.Cleanup(srv.Close)
	s.client = orderingv1connect.NewOrderingAppServiceClient(srv.Client(), srv.URL)
	return s
}

func (s *delegatedShipping) paidOrder() string {
	s.t.Helper()
	a := s.accept(s.quote(defaultTerms))
	s.pay(a)
	return a.OrderNo
}

func (s *delegatedShipping) session(storeID ids.StoreID, caps ...delegation.Capability) ids.DelegationSessionID {
	s.t.Helper()
	_, err := s.delegation.GrantDelegationAuthorization(s.ctx, delegation.DelegationAuthorizationChange{
		AdminID: s.admin, StoreID: storeID, Source: delegation.AuthorizationContract, SourceReference: "CT-2026-0001",
		Capabilities: caps, OperationReason: "test", RequestID: uuid.NewV7().String(), CorrelationID: "corr",
	})
	s.must(err)
	started, err := s.delegation.StartDelegation(s.ctx, delegation.StartDelegationInput{
		AdminID: s.admin, StoreID: storeID, Reason: delegation.ReasonSellerRequest, CaseReference: "HK-2026-0001",
		Capabilities: caps, TTLSeconds: 1800, RequestID: uuid.NewV7().String(), CorrelationID: "corr", UserAgent: "test",
	})
	s.must(err)
	return started.Session.ID
}

func shipMessage(orderNo string) *pb.ShipOrderRequest {
	return &pb.ShipOrderRequest{OrderNo: orderNo, Carrier: pb.Carrier_CARRIER_BLACK_CAT, TrackingNo: "TRK-DELEGATED", RequestId: uuid.New().String()}
}

func (s *delegatedShipping) ship(session ids.DelegationSessionID, msg *pb.ShipOrderRequest) (*pb.ShipOrderResponse, error) {
	req := connect.NewRequest(msg)
	if !session.IsZero() {
		req.Header().Set(adminPrincipalHeader, "1")
		req.Header().Set(httpdelegation.DelegationSessionHeader, session.String())
	}
	res, err := s.client.ShipOrder(context.Background(), req)
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func (s *delegatedShipping) shipRows(result string) int {
	s.t.Helper()
	return s.count("delegation.admin_operation_audit_logs WHERE action = 'ORDER_SHIP' AND capability = 'ORDERS_FULFILL' AND result = $1", result)
}

func (s *delegatedShipping) refused(session ids.DelegationSessionID, orderNo string, code connect.Code) {
	s.t.Helper()
	_, err := s.ship(session, shipMessage(orderNo))
	if connect.CodeOf(err) != code {
		s.t.Fatalf("err = %v, want %s", err, code)
	}
	if got := s.orderStatus(orderNo); got != "PAID" {
		s.t.Fatalf("a refused shipment left the order %s", got)
	}
}

var fulfilCaps = []delegation.Capability{delegation.CapabilityOrdersRead, delegation.CapabilityOrdersFulfill}

func TestDelegatedShipOrderShipsOnceAndLeavesOneAuditRow(t *testing.T) {
	s := newDelegatedShipping(t)
	orderNo := s.paidOrder()
	session := s.session(s.storeID, fulfilCaps...)
	msg := shipMessage(orderNo)
	first, err := s.ship(session, msg)
	s.must(err)
	again, err := s.ship(session, msg)
	s.must(err)
	if !proto.Equal(first, again) {
		t.Fatalf("replay = %v, first = %v", again, first)
	}
	if n := s.count("ordering.shipments sh JOIN ordering.orders o ON o.id = sh.order_id WHERE o.order_no = $1", orderNo); n != 1 {
		t.Fatalf("shipments = %d", n)
	}
	if s.shipRows("SUCCEEDED") != 1 || s.shipRows("REPLAYED") != 1 || s.shipRows("FAILED") != 0 {
		t.Fatalf("audit rows: succeeded %d, replayed %d, failed %d", s.shipRows("SUCCEEDED"), s.shipRows("REPLAYED"), s.shipRows("FAILED"))
	}
	if n := s.count("delegation.admin_operation_audit_logs l WHERE l.action = 'ORDER_SHIP' AND l.resource_id = $1 AND to_jsonb(l)::text NOT LIKE '%0912345678%' AND to_jsonb(l)::text NOT LIKE '%收件人甲%' AND to_jsonb(l)::text NOT LIKE '%測試路%'", orderNo); n != 2 {
		t.Fatalf("audit rows without recipient data = %d", n)
	}
}

func TestOwnerShipOrderLeavesNoDelegatedAuditRow(t *testing.T) {
	s := newDelegatedShipping(t)
	orderNo := s.paidOrder()
	msg := shipMessage(orderNo)
	first, err := s.ship(ids.DelegationSessionID{}, msg)
	s.must(err)
	again, err := s.ship(ids.DelegationSessionID{}, msg)
	s.must(err)
	if !proto.Equal(first, again) || s.orderStatus(orderNo) != "SHIPPED" {
		t.Fatalf("first = %v, again = %v", first, again)
	}
	if n := s.count("delegation.admin_operation_audit_logs"); n != 0 {
		t.Fatalf("audit rows = %d", n)
	}
}

func TestDelegatedShipOrderRefusals(t *testing.T) {
	t.Run("store grant without the capability", func(t *testing.T) {
		s := newDelegatedShipping(t)
		orderNo := s.paidOrder()
		session := s.session(s.storeID, delegation.CapabilityOrdersRead)
		s.refused(session, orderNo, connect.CodePermissionDenied)
		if s.shipRows("FAILED") != 1 || s.shipRows("SUCCEEDED") != 0 {
			t.Fatalf("failed %d, succeeded %d", s.shipRows("FAILED"), s.shipRows("SUCCEEDED"))
		}
	})
	t.Run("admin role without the permission", func(t *testing.T) {
		s := newDelegatedShipping(t)
		orderNo := s.paidOrder()
		session := s.session(s.storeID, fulfilCaps...)
		s.exec(`DELETE FROM identity.admin_roles WHERE admin_id = $1`, s.admin)
		s.refused(session, orderNo, connect.CodePermissionDenied)
		if s.shipRows("FAILED") != 1 {
			t.Fatalf("failed rows = %d", s.shipRows("FAILED"))
		}
	})
	t.Run("another store's order", func(t *testing.T) {
		s := newDelegatedShipping(t)
		orderNo := s.paidOrder()
		account := lifecycleAccount(t, s.ctx, s.modules.accounts, "other-seller")
		other, err := sellerfixture.ExposableStoreNamed(s.ctx, s.d, account, s.now, "別家店", shippingfixture.DefaultProfile(s.d, func() time.Time { return s.now }))
		s.must(err)
		session := s.session(other, fulfilCaps...)
		s.refused(session, orderNo, connect.CodeNotFound)
		if s.shipRows("FAILED") != 1 || s.shipRows("SUCCEEDED") != 0 {
			t.Fatalf("failed %d, succeeded %d", s.shipRows("FAILED"), s.shipRows("SUCCEEDED"))
		}
	})
	t.Run("ended session", func(t *testing.T) {
		s := newDelegatedShipping(t)
		orderNo := s.paidOrder()
		session := s.session(s.storeID, fulfilCaps...)
		_, err := s.delegation.EndOwnDelegationSession(s.ctx, session, s.admin)
		s.must(err)
		_, err = s.ship(session, shipMessage(orderNo))
		if err == nil || s.orderStatus(orderNo) != "PAID" || s.shipRows("SUCCEEDED") != 0 {
			t.Fatalf("err = %v, status = %s", err, s.orderStatus(orderNo))
		}
	})
}
