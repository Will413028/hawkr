//go:build integration

package payment

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"connectrpc.com/connect"
	"github.com/riverqueue/river"
	"google.golang.org/genproto/googleapis/type/date"
	"google.golang.org/genproto/googleapis/type/money"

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
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type discardQueue struct{}

func (discardQueue) Enqueue(context.Context, river.JobArgs, *river.InsertOpts) error { return nil }

type activeOwners struct{}

func (activeOwners) OwnerContactEmail(context.Context, int64) (string, bool, error) {
	return "seller@example.com", true, nil
}

func TestEveryAuditedPaymentProcedureWritesOneRecordForTheCaller(t *testing.T) {
	t.Parallel()
	d := pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: inbox.Schema, Dir: inbox.Migrations()},
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: "payment", Dir: payment.Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
	))
	now := time.Date(2026, 11, 14, 4, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	log := slog.New(slog.DiscardHandler)
	audit := adminaudit.New(d, clock)
	owners := activeOwners{}
	m := payment.New(payment.Deps{
		Parties: partyfixture.Each(nil, func(_ context.Context, storeID int64) (int64, error) { return -storeID, nil }),
		DB:      d, Events: events.NewBus(), Jobs: discardQueue{}, Inbox: inbox.New(inbox.Deps{DB: d, Jobs: discardQueue{}, Now: clock, Logger: log}),
		Audit: audit, Provider: payment.NewFake(), Owners: owners, Now: clock, Logger: log,
		Charge: payment.NewChargeFake(),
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
			exec(`INSERT INTO payment.payments (id, buyer_id, amount, currency, provider, description, status, external_payment_id, external_charge_id, paid_at, created_at, updated_at)
VALUES ($1, $2, 100, 'TWD', $3, '藍色 T 恤', 'SUCCEEDED', 'pi_x', 'ch_x', $4, $4, $4)`, paymentID, store, payment.ChargeFakeName, now)
			exec(`INSERT INTO payment.payment_orders (id, payment_id, order_no, store_id, amount, currency, created_at, released_at, settle_blocked_reason, settle_blocked_at)
VALUES ($1, $2, $3, $4, 100, 'TWD', $5, $5, 'ACCOUNT_INACTIVE', $5)`, orderID, paymentID, "AUDIT-"+orderID.String(), store, now)
			_, err := client.RetryOrderSettlement(ctx, connect.NewRequest(&adminpb.RetryOrderSettlementRequest{PaymentOrderId: orderID.String(), Note: "賣家帳戶已補齊"}))
			return "payment_order", orderID.String(), err
		},
		paymentv1alpha1connect.PaymentAdminServiceRecordExternalSettlementPayoutProcedure: func(store int64) (string, string, error) {
			paymentID, orderID := uuid.NewV7(), uuid.NewV7()
			exec(`INSERT INTO payment.closed_stores (store_id, closed_at) VALUES ($1, $2)`, store, now)
			exec(`INSERT INTO payment.payments (id, buyer_id, amount, currency, provider, description, status, external_payment_id, external_charge_id, paid_at, settlement_currency, settlement_amount, settlement_fee, exchange_rate, created_at, updated_at)
VALUES ($1, $2, 100, 'TWD', $3, '藍色 T 恤', 'SUCCEEDED', $5, $6, $4, 'TWD', 100, 10, 1, $4, $4)`, paymentID, store, payment.ChargeFakeName, now, "pi_"+paymentID.String(), "ch_"+paymentID.String())
			exec(`INSERT INTO payment.payment_orders (id, payment_id, order_no, store_id, amount, currency, created_at, released_at, settlement_currency, settlement_amount, settlement_net, settle_blocked_reason, settle_blocked_at)
VALUES ($1, $2, $3, $4, 100, 'TWD', $5, $5, 'TWD', 100, 81, 'ACCOUNT_INACTIVE', $5)`, orderID, paymentID, "PAYOUT-"+orderID.String(), store, now)
			_, err := client.RecordExternalSettlementPayout(ctx, connect.NewRequest(&adminpb.RecordExternalSettlementPayoutRequest{
				PaymentOrderId: orderID.String(), ExpectedAmount: &money.Money{CurrencyCode: "TWD", Units: 81},
				TransferredOn: &date.Date{Year: 2026, Month: 11, Day: 13}, Reference: "TX-2",
			}))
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
		paymentv1alpha1connect.PaymentAdminServiceRetryPaymentRefundProcedure: func(store int64) (string, string, error) {
			_, refundID, _ := seedRefund(t, exec, now, store, "NEEDS_ACTION")
			_, err := client.RetryPaymentRefund(ctx, connect.NewRequest(&adminpb.RetryPaymentRefundRequest{RefundId: refundID.String(), Note: "原卡已恢復"}))
			return "payment_refund", refundID.String(), err
		},
		paymentv1alpha1connect.PaymentAdminServiceRecordExternalPaymentRefundProcedure: func(store int64) (string, string, error) {
			_, refundID, _ := seedRefund(t, exec, now, store, "NEEDS_ACTION")
			_, err := client.RecordExternalPaymentRefund(ctx, connect.NewRequest(&adminpb.RecordExternalPaymentRefundRequest{
				RefundId: refundID.String(), TransferredOn: &date.Date{Year: 2026, Month: 11, Day: 13}, Reference: "TX-1",
			}))
			return "payment_refund", refundID.String(), err
		},
		paymentv1alpha1connect.PaymentAdminServiceRecordPaymentRefundDisputeRecoveryProcedure: func(store int64) (string, string, error) {
			paymentID, refundID, _ := seedRefund(t, exec, now, store, "NEEDS_ACTION")
			external := "dp_" + refundID.String()
			exec(`INSERT INTO payment.disputes (id, provider, external_dispute_id, payment_id, external_payment_id, status, opened_at, closed_at, fetched_at)
VALUES ($1, $2, $3, $4, $5, 'lost', $6, $6, $6)`, uuid.NewV7(), payment.ChargeFakeName, external, paymentID, "pi_"+paymentID.String(), now)
			_, err := client.RecordPaymentRefundDisputeRecovery(ctx, connect.NewRequest(&adminpb.RecordPaymentRefundDisputeRecoveryRequest{RefundId: refundID.String(), ExternalDisputeId: external}))
			return "payment_refund", refundID.String(), err
		},
		paymentv1alpha1connect.PaymentAdminServiceResolvePaymentRefundDuplicateProcedure: func(store int64) (string, string, error) {
			_, refundID, attemptID := seedRefund(t, exec, now, store, "SUCCEEDED")
			id := uuid.NewV7()
			exec(`INSERT INTO payment.refund_duplicates (id, refund_id, attempt_id, found_at) VALUES ($1, $2, $3, $4)`, id, refundID, attemptID, now)
			listed, err := client.ListPaymentRefundDuplicates(ctx, connect.NewRequest(&adminpb.ListPaymentRefundDuplicatesRequest{}))
			if err != nil || len(listed.Msg.GetDuplicates()) != 1 || listed.Msg.GetDuplicates()[0].GetId() != id.String() {
				t.Errorf("待處理的重複退款 = %v，err = %v", listed, err)
			}
			_, err = client.ResolvePaymentRefundDuplicate(ctx, connect.NewRequest(&adminpb.ResolvePaymentRefundDuplicateRequest{
				Id: id.String(), Resolution: adminpb.PaymentRefundDuplicateResolution_PAYMENT_REFUND_DUPLICATE_RESOLUTION_ABSORBED, Note: "金額小",
			}))
			after, listErr := client.ListPaymentRefundDuplicates(ctx, connect.NewRequest(&adminpb.ListPaymentRefundDuplicatesRequest{}))
			if listErr != nil || len(after.Msg.GetDuplicates()) != 0 {
				t.Errorf("處理後還列出 %v，err = %v", after, listErr)
			}
			return "payment_refund_duplicate", id.String(), err
		},
		paymentv1alpha1connect.PaymentAdminServiceAssignPaymentDisputeProcedure: func(store int64) (string, string, error) {
			paymentID, first, second, disputeID := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
			exec(`INSERT INTO payment.payments (id, buyer_id, amount, currency, provider, description, status, external_payment_id, external_charge_id, paid_at, created_at, updated_at)
VALUES ($1, $2, 200, 'TWD', $3, '藍色 T 恤', 'SUCCEEDED', $5, 'ch_d', $4, $4, $4)`, paymentID, store, payment.ChargeFakeName, now, "pi_"+paymentID.String())
			exec(`INSERT INTO payment.payment_attempts (id, payment_id, provider, external_payment_id, state, called_at, fetched_at, created_at) VALUES ($1, $2, $3, $4, 'SUCCEEDED', $5, $5, $5)`, uuid.NewV7(), paymentID, payment.ChargeFakeName, "pi_"+paymentID.String(), now)
			for _, id := range []uuid.UUID{first, second} {
				exec(`INSERT INTO payment.payment_orders (id, payment_id, order_no, store_id, amount, currency, created_at) VALUES ($1, $2, $3, $4, 100, 'TWD', $5)`, id, paymentID, "AUDIT-"+id.String(), store, now)
			}
			exec(`INSERT INTO payment.disputes (id, provider, external_dispute_id, payment_id, external_payment_id, status, opened_at, fetched_at, settlement_currency, settlement_debited, allocation, allocation_decided_at)
VALUES ($1, $2, $3, $4, $5, 'needs_response', $6, $6, 'TWD', 50, 'MANUAL', $6)`, disputeID, payment.ChargeFakeName, "dp_"+disputeID.String(), paymentID, "pi_"+paymentID.String(), now)
			_, err := client.AssignPaymentDispute(ctx, connect.NewRequest(&adminpb.AssignPaymentDisputeRequest{DisputeId: disputeID.String(), PaymentOrderId: second.String(), Reason: "買家指第二張"}))
			return "payment_dispute", disputeID.String(), err
		},
		paymentv1alpha1connect.PaymentAdminServiceSetPaymentDisputeAbsorbedProcedure: func(store int64) (string, string, error) {
			paymentID, refundID, _ := seedRefund(t, exec, now, store, "NEEDS_ACTION")
			disputeID := uuid.NewV7()
			exec(`INSERT INTO payment.disputes (id, provider, external_dispute_id, payment_id, external_payment_id, status, opened_at, fetched_at)
VALUES ($1, $2, $3, $4, $5, 'needs_response', $6, $6)`, disputeID, payment.ChargeFakeName, "dp_"+refundID.String(), paymentID, "pi_"+paymentID.String(), now)
			_, err := client.SetPaymentDisputeAbsorbed(ctx, connect.NewRequest(&adminpb.SetPaymentDisputeAbsorbedRequest{DisputeId: disputeID.String(), PlatformAbsorbed: true, Reason: "有送達證明"}))
			return "payment_dispute", disputeID.String(), err
		},
	}
	paymentID, stuckID, attemptID := seedRefund(t, exec, now, 400, "NEEDS_ACTION")
	exec(`UPDATE payment.refund_attempts SET failure_reason = 'provider_not_found' WHERE id = $1`, attemptID)
	exec(`INSERT INTO payment.disputes (id, provider, external_dispute_id, payment_id, external_payment_id, status, opened_at, fetched_at)
VALUES ($1, $2, 'dp_open', $3, $4, 'needs_response', $5, $5)`, uuid.NewV7(), payment.ChargeFakeName, paymentID, "pi_"+paymentID.String(), now)
	listed, err := client.ListPaymentRefunds(ctx, connect.NewRequest(&adminpb.ListPaymentRefundsRequest{}))
	if err != nil || len(listed.Msg.GetRefunds()) != 1 {
		t.Fatalf("refunds = %v, err = %v", listed, err)
	}
	got := listed.Msg.GetRefunds()[0]
	if got.GetId() != stuckID.String() || got.GetCurrentAttemptId() != attemptID.String() || !got.GetNeedsActionTime().AsTime().Equal(now) ||
		!got.GetRetryRequiresConfirmation() || !got.GetHasOpenDispute() {
		t.Errorf("refund = %v", got)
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

func seedRefund(t *testing.T, exec func(string, ...any), now time.Time, store int64, status string) (paymentID, refundID, attemptID uuid.UUID) {
	t.Helper()
	paymentID, refundID, attemptID = uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	orderID := uuid.NewV7()
	exec(`INSERT INTO payment.payments (id, buyer_id, amount, currency, provider, description, status, external_payment_id, external_charge_id, paid_at, created_at, updated_at)
VALUES ($1, $2, 100, 'TWD', $3, '藍色 T 恤', 'SUCCEEDED', $5, $6, $4, $4, $4)`, paymentID, store, payment.ChargeFakeName, now, "pi_"+paymentID.String(), "ch_"+paymentID.String())
	exec(`INSERT INTO payment.payment_orders (id, payment_id, order_no, store_id, amount, currency, created_at)
VALUES ($1, $2, $3, $4, 100, 'TWD', $5)`, orderID, paymentID, "REFUND-"+orderID.String(), store, now)
	exec(`INSERT INTO payment.refunds (id, payment_order_id, request_key, amount, currency, status, created_at, updated_at, status_changed_at)
VALUES ($1, $2, $3, 100, 'TWD', $4, $5, $5, $5)`, refundID, orderID, "audit:"+refundID.String(), status, now)
	state, reason := "FAILED", any("provider_failed")
	if status == "SUCCEEDED" {
		state, reason = "SUCCEEDED", nil
	}
	exec(`INSERT INTO payment.refund_attempts (id, refund_id, external_refund_id, called_at, state, failure_reason, closed_at, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $4, $4)`, attemptID, refundID, "re_"+attemptID.String(), now, state, reason)
	return paymentID, refundID, attemptID
}

func TestAnomalyOnlyListsEveryRefundAPersonMustHandle(t *testing.T) {
	t.Parallel()
	d := pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: inbox.Schema, Dir: inbox.Migrations()},
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: "payment", Dir: payment.Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
	))
	now := time.Date(2026, 11, 14, 4, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	log := slog.New(slog.DiscardHandler)
	m := payment.New(payment.Deps{
		Parties: partyfixture.Each(nil, func(_ context.Context, storeID int64) (int64, error) { return -storeID, nil }),
		DB:      d, Events: events.NewBus(), Jobs: discardQueue{}, Inbox: inbox.New(inbox.Deps{DB: d, Jobs: discardQueue{}, Now: clock, Logger: log}),
		Audit: adminaudit.New(d, clock), Provider: payment.NewFake(), Owners: activeOwners{}, Now: clock, Logger: log,
		Charge: payment.NewChargeFake(),
	})
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Conn(ctx).Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	_, stuck, _ := seedRefund(t, exec, now, 1, "NEEDS_ACTION")
	_, anomaly, _ := seedRefund(t, exec, now, 2, "NEEDS_ACTION")
	exec("UPDATE payment.refunds SET status = 'ANOMALY' WHERE id = $1", anomaly)
	seedRefund(t, exec, now, 3, "SUCCEEDED")
	res, err := NewAdmin(m).ListPaymentRefunds(ctx, connect.NewRequest(&adminpb.ListPaymentRefundsRequest{AnomalyOnly: true}))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range res.Msg.GetRefunds() {
		got = append(got, r.GetId())
	}
	slices.Sort(got)
	want := []string{stuck.String(), anomaly.String()}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("要人處理的退款 = %v，要 %v", got, want)
	}
}
