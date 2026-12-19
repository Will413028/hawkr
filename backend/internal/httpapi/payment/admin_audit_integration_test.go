//go:build integration

package payment

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/httpapi/adminauth"
	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/payment/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/payment/v1alpha1/paymentv1alpha1connect"
	paymentpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/payment/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type discardQueue struct{}

func (discardQueue) Enqueue(context.Context, river.JobArgs, *river.InsertOpts) error { return nil }

type activeOwners struct{}

func (activeOwners) OwnerActive(context.Context, int64) (bool, error) { return true, nil }
func (activeOwners) OwnerContactEmail(context.Context, int64) (string, bool, error) {
	return "seller@example.com", true, nil
}

type noOrders struct{}

func (noOrders) OrderForPayment(context.Context, string) (payment.PaymentOrder, error) {
	return payment.PaymentOrder{}, errors.New("not used")
}

func TestEveryAuditedPaymentProcedureWritesOneRecordForTheCaller(t *testing.T) {
	t.Parallel()
	d := pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: inbox.Schema, Dir: inbox.Migrations()},
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: "payment", Dir: payment.Migrations()},
	))
	now := time.Date(2026, 11, 14, 4, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	log := slog.New(slog.DiscardHandler)
	audit := adminaudit.New(d, clock)
	m := payment.New(payment.Deps{
		DB: d, Events: events.NewBus(), Jobs: discardQueue{}, Inbox: inbox.New(inbox.Deps{DB: d, Jobs: discardQueue{}, Now: clock, Logger: log}),
		Audit: audit, Provider: payment.NewFake(), Owners: activeOwners{}, Now: clock, Logger: log,
		Charge: payment.NewChargeFake(), PaymentOrders: noOrders{},
	})
	path, handler := paymentv1alpha1connect.NewPaymentAdminServiceHandler(NewAdmin(m))
	mux := http.NewServeMux()
	mux.Handle(path, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r.WithContext(rpc.WithPrincipal(r.Context(), identity.Principal{Kind: identity.PrincipalAdmin, ID: 77})))
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	client := paymentv1alpha1connect.NewPaymentAdminServiceClient(srv.Client(), srv.URL)
	ctx := context.Background()

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Conn(ctx).Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	const insertRow = `INSERT INTO payment.accounts (store_id, provider, requirement_collection, created_at, updated_at, %s) VALUES ($1, 'fake', 'PROVIDER', $2, $2, $3)`
	failedRow := func(store int64) {
		exec(strings.Replace(insertRow, "%s", "create_failed_at", 1), store, now, now)
	}
	blockedRow := func(store int64) {
		exec(`INSERT INTO payment.accounts (store_id, provider, requirement_collection, created_at, updated_at, purge_pending_at, purge_blocked_at, purge_blocked_reason)
VALUES ($1, 'fake', 'PROVIDER', $2, $2, $2, $2, 'provider_refused：no')`, store, now)
	}
	account := func(store int64, err error) (string, string, error) {
		return "payment_account", rpc.FormatID(store), err
	}
	scenarios := map[string]func(store int64) (targetType, targetID string, err error){
		paymentv1alpha1connect.PaymentAdminServiceRetryPaymentAccountCreateProcedure: func(store int64) (string, string, error) {
			failedRow(store)
			_, err := client.RetryPaymentAccountCreate(ctx, connect.NewRequest(&adminpb.RetryPaymentAccountCreateRequest{StoreId: rpc.FormatID(store)}))
			return account(store, err)
		},
		paymentv1alpha1connect.PaymentAdminServiceRetryPaymentAccountPurgeProcedure: func(store int64) (string, string, error) {
			blockedRow(store)
			_, err := client.RetryPaymentAccountPurge(ctx, connect.NewRequest(&adminpb.RetryPaymentAccountPurgeRequest{StoreId: rpc.FormatID(store)}))
			return account(store, err)
		},
		paymentv1alpha1connect.PaymentAdminServiceDeletePaymentAccountMappingProcedure: func(store int64) (string, string, error) {
			blockedRow(store)
			_, err := client.DeletePaymentAccountMapping(ctx, connect.NewRequest(&adminpb.DeletePaymentAccountMappingRequest{StoreId: rpc.FormatID(store)}))
			return account(store, err)
		},
		paymentv1alpha1connect.PaymentAdminServiceRetryOrderSettlementProcedure: func(store int64) (string, string, error) {
			paymentID, orderID := uuid.NewV7(), uuid.NewV7()
			exec(`INSERT INTO payment.payments (id, buyer_id, amount, currency, provider, description, status, external_payment_id, external_charge_id, paid_at, create_called_at, created_at, updated_at)
VALUES ($1, $2, 100, 'TWD', $3, '藍色 T 恤', 'SUCCEEDED', 'pi_x', 'ch_x', $4, $4, $4, $4)`, paymentID, store, payment.ChargeFakeName, now)
			exec(`INSERT INTO payment.payment_orders (id, payment_id, order_no, store_id, amount, currency, created_at, released_at, settle_blocked_reason, settle_blocked_at)
VALUES ($1, $2, $3, $4, 100, 'TWD', $5, $5, 'ACCOUNT_INACTIVE', $5)`, orderID, paymentID, "AUDIT-"+orderID.String(), store, now)
			_, err := client.RetryOrderSettlement(ctx, connect.NewRequest(&adminpb.RetryOrderSettlementRequest{PaymentOrderId: orderID.String(), Note: "賣家帳戶已補齊"}))
			return "payment_order", orderID.String(), err
		},
		paymentv1alpha1connect.PaymentAdminServiceResolvePaymentAnomalyProcedure: func(store int64) (string, string, error) {
			id := uuid.NewV7()
			exec(`INSERT INTO payment.payments (id, buyer_id, amount, currency, provider, description, status, failure_reason, created_at, updated_at)
VALUES ($1, $2, 100, 'TWD', $3, '藍色 T 恤', 'ANOMALY', 'lookup_failed', $4, $4)`, id, store, payment.ChargeFakeName, now)
			_, err := client.ResolvePaymentAnomaly(ctx, connect.NewRequest(&adminpb.ResolvePaymentAnomalyRequest{
				Kind: paymentpb.PaymentAnomalyKind_PAYMENT_ANOMALY_KIND_PAYMENT, Id: id.String(),
				Outcome: paymentpb.PaymentAnomalyOutcome_PAYMENT_ANOMALY_OUTCOME_FAILED,
				Reason:  paymentpb.PaymentAnomalyResolutionReason_PAYMENT_ANOMALY_RESOLUTION_REASON_PROVIDER_NOT_EXECUTED, Note: "在 provider 查無這筆",
			}))
			return "payment_payment", id.String(), err
		},
	}
	store := int64(500)
	for _, procedure := range adminauth.AuditedProcedures() {
		if !strings.HasPrefix(procedure, "/hawkr.admin.payment.") {
			continue
		}
		run, ok := scenarios[procedure]
		if !ok {
			t.Errorf("%s 宣告為 audited，但這裡沒有情境", procedure)
			continue
		}
		store++
		targetType, targetID, err := run(store)
		if err != nil {
			t.Errorf("%s：%v", procedure, err)
			continue
		}
		recs, err := audit.List(ctx, adminaudit.Filter{Action: procedure})
		if err != nil || len(recs) != 1 || recs[0].AdminID != 77 || recs[0].TargetType != targetType || recs[0].TargetID != targetID {
			t.Errorf("%s：紀錄=%+v err=%v，預期恰好一筆（管理員 77、對象 %s/%s）", procedure, recs, err, targetType, targetID)
		}
	}
	for procedure := range scenarios {
		if !strings.Contains(strings.Join(adminauth.AuditedProcedures(), ","), procedure) {
			t.Errorf("%s 有情境但宣告表沒有標成 audited", procedure)
		}
	}
}
