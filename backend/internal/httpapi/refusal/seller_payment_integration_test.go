//go:build integration

package refusal_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/Will413028/hawkr/backend/internal/httpapi/httpapitest"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/stripe"

	paymentpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/payment/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
)

const sellerApp = "seller.v1alpha1.SellerAppService"

func (w *world) storeSnapshot(a actor) func(*testing.T) string {
	return w.snapshot(
		from("seller.stores WHERE store_id = $1", a.store),
		from("payment.accounts WHERE store_id = $1", a.store),
		from("payment.payment_orders WHERE store_id = $1", a.store),
	)
}

func (w *world) storeCode(t *testing.T, a actor) string {
	t.Helper()
	return w.text(t, "SELECT store_code::text FROM seller.stores WHERE store_id = $1", a.store)
}

func (w *world) connected(t *testing.T) actor {
	t.Helper()
	a := w.merchant(t)
	ctx := context.Background()
	if err := w.stack.Payment.RequestAccount(ctx, a.store, a.account, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := w.stack.Payment.EnsureAccount(ctx, a.store, true); err != nil {
		t.Fatal(err)
	}
	return a
}

func storeCase(setup func(w *world, t *testing.T) actor, call func(w *world, who actor, store string) (proto.Message, error)) caseSetup {
	return func(t *testing.T, w *world) probe {
		a, b := setup(w, t), w.merchant(t)
		return probe{
			target: storeKey(a), absent: missingNumber,
			as: func(_ *testing.T, sent string) (proto.Message, error) { return call(w, b, sent) },
			owner: func(t *testing.T) {
				_, err := call(w, a, storeKey(a))
				ownerOK(t, err)
			},
			snapshot: w.storeSnapshot(a),
			secrets:  []string{w.storeCode(t, a)},
		}
	}
}

func payoutViewCase(t *testing.T, _ *world) probe {
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Type", "application/json")
		_, _ = rw.Write([]byte(`{"object":"account_session","client_secret":"accs_refusal","expires_at":4102444800}`))
	}))
	t.Cleanup(srv.Close)
	client, err := stripe.New(stripe.Config{Logger: slog.New(slog.DiscardHandler), BaseURL: srv.URL, SecretKey: "sk_test_x", WebhookSecret: "whsec_x", AccountNamespace: "refusal"})
	client = must(t, client, err)
	provider, err := payment.NewStripe(client, payment.RequirementCollectionValues()[0], "pk_test_refusal")
	provider = must(t, provider, err)
	w := newWorld(t, func(o *httpapitest.Options) { o.Payments = provider })
	a, b := w.merchant(t), w.merchant(t)
	w.exec(t, `INSERT INTO payment.accounts (store_id, owner_account_id, provider, requirement_collection, status, external_account_id, create_called_at, create_completed_at, created_at, updated_at)
		VALUES ($1, $2, 'stripe', $3, 'UNDER_REVIEW', $4, now(), now(), now(), now())`, a.store, a.account, string(payment.RequirementCollectionValues()[0]), "acct_"+nonce())
	view := func(who actor, store string) (proto.Message, error) {
		return reply(w.sellerApp().CreatePayoutViewSession(context.Background(), as(who, &pb.CreatePayoutViewSessionRequest{
			StoreId: store, EmbeddedRuntimes: []paymentpb.EmbeddedRuntime{paymentpb.EmbeddedRuntime_EMBEDDED_RUNTIME_STRIPE_CONNECT_JS},
		})))
	}
	return probe{
		target: storeKey(a), absent: missingNumber,
		as: func(_ *testing.T, sent string) (proto.Message, error) { return view(b, sent) },
		owner: func(t *testing.T) {
			_, err := view(a, storeKey(a))
			ownerOK(t, err)
		},
		snapshot: w.storeSnapshot(a),
		secrets:  []string{"accs_refusal", w.storeCode(t, a)},
	}
}

type earningsSeller struct {
	seller  actor
	orderNo string
}

func (w *world) earning(t *testing.T) earningsSeller {
	t.Helper()
	buyer, seller := w.customer(t), w.merchant(t)
	orderNo := w.unpaidOrder(t, buyer, seller)
	created, err := w.payment.CreatePayment(context.Background(), as(buyer, &paymentpb.CreatePaymentRequest{OrderNos: []string{orderNo}}))
	ok(t, created, err)
	return earningsSeller{seller: seller, orderNo: orderNo}
}

func orderEarningsCase(byStore bool) caseSetup {
	return func(t *testing.T, w *world) probe {
		a, b := w.earning(t), w.earning(t)
		get := func(who actor, store, orderNo string) (proto.Message, error) {
			return reply(w.sellerApp().GetMyOrderEarnings(context.Background(), as(who, &pb.GetMyOrderEarningsRequest{StoreId: store, OrderNo: orderNo})))
		}
		target, absent := a.orderNo, missingOrderNo()
		if byStore {
			target, absent = storeKey(a.seller), missingNumber
		}
		return probe{
			target: target, absent: absent,
			as: func(_ *testing.T, sent string) (proto.Message, error) {
				if byStore {
					return get(b.seller, sent, b.orderNo)
				}
				return get(b.seller, storeKey(b.seller), sent)
			},
			owner: func(t *testing.T) {
				_, err := get(a.seller, storeKey(a.seller), a.orderNo)
				ownerOK(t, err)
			},
			snapshot: w.storeSnapshot(a.seller),
			secrets:  []string{w.storeCode(t, a.seller)},
		}
	}
}

func sellerPaymentCases() map[string]caseSetup {
	ctx := context.Background()
	merchant := func(w *world, t *testing.T) actor { return w.merchant(t) }
	connected := func(w *world, t *testing.T) actor { return w.connected(t) }
	return map[string]caseSetup{
		key(sellerApp, "GetMyPaymentAccount", "store_id"): storeCase(connected, func(w *world, who actor, store string) (proto.Message, error) {
			return reply(w.sellerApp().GetMyPaymentAccount(ctx, as(who, &pb.GetMyPaymentAccountRequest{StoreId: store})))
		}),
		key(sellerApp, "RefreshMyPaymentAccount", "store_id"): storeCase(connected, func(w *world, who actor, store string) (proto.Message, error) {
			return reply(w.sellerApp().RefreshMyPaymentAccount(ctx, as(who, &pb.RefreshMyPaymentAccountRequest{StoreId: store})))
		}),
		key(sellerApp, "CreatePaymentOnboardingSession", "store_id"): storeCase(connected, func(w *world, who actor, store string) (proto.Message, error) {
			return reply(w.sellerApp().CreatePaymentOnboardingSession(ctx, as(who, &pb.CreatePaymentOnboardingSessionRequest{
				StoreId: store, Destination: pb.OnboardingReturnDestination_ONBOARDING_RETURN_DESTINATION_WEBSITE_EARNINGS,
			})))
		}),
		key(sellerApp, "CreatePayoutViewSession", "store_id"): payoutViewCase,
		key(sellerApp, "GetMyEarningsBalances", "store_id"): storeCase(merchant, func(w *world, who actor, store string) (proto.Message, error) {
			return reply(w.sellerApp().GetMyEarningsBalances(ctx, as(who, &pb.GetMyEarningsBalancesRequest{StoreId: store})))
		}),
		key(sellerApp, "GetMyEarningsSummary", "store_id"): storeCase(merchant, func(w *world, who actor, store string) (proto.Message, error) {
			now := time.Now()
			return reply(w.sellerApp().GetMyEarningsSummary(ctx, as(who, &pb.GetMyEarningsSummaryRequest{StoreId: store, Year: int32(now.Year()), Month: int32(now.Month())})))
		}),
		key(sellerApp, "ListMyEarningsEntries", "store_id"): storeCase(merchant, func(w *world, who actor, store string) (proto.Message, error) {
			return reply(w.sellerApp().ListMyEarningsEntries(ctx, as(who, &pb.ListMyEarningsEntriesRequest{StoreId: store})))
		}),
		key(sellerApp, "ListMyPayoutTransfers", "store_id"): storeCase(merchant, func(w *world, who actor, store string) (proto.Message, error) {
			return reply(w.sellerApp().ListMyPayoutTransfers(ctx, as(who, &pb.ListMyPayoutTransfersRequest{StoreId: store})))
		}),
		key(sellerApp, "GetMyOrderEarnings", "order_no"): orderEarningsCase(false),
		key(sellerApp, "GetMyOrderEarnings", "store_id"): orderEarningsCase(true),
	}
}
