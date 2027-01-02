//go:build integration

package delegation

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) collectEnded() *[]SessionEnded {
	var got []SessionEnded
	events.Subscribe(f.bus, func(_ context.Context, e SessionEnded) error {
		got = append(got, e)
		return nil
	})
	return &got
}

func (f *fixture) storedEndReason(t *testing.T, id ids.DelegationSessionID) string {
	t.Helper()
	var reason *string
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT end_reason FROM delegation.delegated_operation_sessions WHERE id = $1`, id).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	if reason == nil {
		return ""
	}
	return *reason
}

func TestEverySessionEndPathSendsExactlyOneSummary(t *testing.T) {
	ctx := context.Background()
	paths := []struct {
		name    string
		want    EndReason
		trigger func(t *testing.T, f *fixture, s issuedSession, admin ids.AdminID, governor ids.AdminID)
	}{
		{"operator ends", EndedByOperator, func(t *testing.T, f *fixture, s issuedSession, _, _ ids.AdminID) {
			if err := f.end(ctx, s); err != nil {
				t.Fatal(err)
			}
		}},
		{"governance revoke", EndRevoked, func(t *testing.T, f *fixture, s issuedSession, _ ids.AdminID, governor ids.AdminID) {
			if _, err := f.m.RevokeDelegation(ctx, RevokeDelegationInput{SessionID: s.Session.ID, AdminID: governor, Reason: "治理撤銷"}); err != nil {
				t.Fatal(err)
			}
		}},
		{"hard expiry", EndExpired, func(t *testing.T, f *fixture, _ issuedSession, _, _ ids.AdminID) {
			f.now = f.now.Add(model.DelegationTTL + time.Minute)
			if n, err := f.m.SweepExpiredDelegations(ctx); err != nil || n != 1 {
				t.Fatalf("sweep = %d, %v", n, err)
			}
		}},
		{"idle expiry", EndIdleExpired, func(t *testing.T, f *fixture, _ issuedSession, _, _ ids.AdminID) {
			f.now = f.now.Add(model.DelegationIdleTimeout + time.Minute)
			if n, err := f.m.SweepExpiredDelegations(ctx); err != nil || n != 1 {
				t.Fatalf("sweep = %d, %v", n, err)
			}
		}},
		{"operator signs out", OperatorSignedOut, func(t *testing.T, f *fixture, _ issuedSession, admin ids.AdminID, _ ids.AdminID) {
			if err := f.m.EndDelegationsOfAdmin(ctx, admin); err != nil {
				t.Fatal(err)
			}
		}},
		{"store unavailable", StoreUnavailable, func(t *testing.T, f *fixture, _ issuedSession, _, _ ids.AdminID) {
			if err := f.db.InTx(ctx, func(ctx context.Context) error {
				return events.Publish(ctx, f.bus, seller.StoreClosed{StoreID: testStore, StoreCode: 7, AccountID: idfixture.Account(8)})
			}); err != nil {
				t.Fatal(err)
			}
		}},
		{"authorization revoked", StoreAuthorizationRevoke, func(t *testing.T, f *fixture, _ issuedSession, _ ids.AdminID, governor ids.AdminID) {
			if _, err := f.m.RevokeDelegationAuthorization(ctx, DelegationAuthorizationRevocation{AdminID: governor, StoreID: testStore, Reason: "賣家終止合作"}); err != nil {
				t.Fatal(err)
			}
		}},
		{"operator loses the role", OperatorDeauthorized, func(t *testing.T, f *fixture, _ issuedSession, admin ids.AdminID, _ ids.AdminID) {
			if _, err := f.identity.RevokeAdminRole(ctx, roleChange(admin)); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, p := range paths {
		t.Run(p.name, func(t *testing.T) {
			f := setup(t)
			ended := f.collectEnded()
			admin := f.delegationAdmin(t, "ops@hawkr.example", true)
			governor := f.delegationAdmin(t, "governor@hawkr.example", true)
			f.grant(t, admin, testStore)
			s := f.start(t, startInput(admin, testStore, "ik-1"))

			p.trigger(t, f, s, admin, governor)
			if len(*ended) != 1 {
				t.Fatalf("結束時要發恰好一則摘要事件：%+v", *ended)
			}
			e := (*ended)[0]
			if e.SessionID != s.Session.ID || e.StoreID != testStore || e.EndReason != p.want || e.Reason != ReasonSellerRequest || e.EventID.String() == "" {
				t.Fatalf("事件 = %+v，要 %s", e, p.want)
			}
			if got := f.storedEndReason(t, s.Session.ID); got != string(p.want) {
				t.Fatalf("儲存的結束原因 = %q，要 %q", got, p.want)
			}

			if err := f.end(ctx, s); err != nil {
				t.Fatal(err)
			}
			if err := f.m.EndDelegationsOfAdmin(ctx, admin); err != nil {
				t.Fatal(err)
			}
			if err := f.db.InTx(ctx, func(ctx context.Context) error {
				return events.Publish(ctx, f.bus, seller.StoreClosed{StoreID: testStore, StoreCode: 7, AccountID: idfixture.Account(8)})
			}); err != nil {
				t.Fatal(err)
			}
			f.now = f.now.Add(time.Hour)
			if n, err := f.m.SweepExpiredDelegations(ctx); err != nil || n != 0 {
				t.Fatalf("已結束的 session 不再被掃：%d, %v", n, err)
			}
			if _, err := f.m.SweepExpiredDelegations(ctx); err != nil {
				t.Fatal(err)
			}
			if len(*ended) != 1 {
				t.Fatalf("重跑不重發：%+v", *ended)
			}
		})
	}
}

func TestRevokingAnEndedSessionKeepsTheEarlierEndAndSendsNothingMore(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	ended := f.collectEnded()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	governor := f.delegationAdmin(t, "governor@hawkr.example", true)
	f.grant(t, admin, testStore)
	s := f.start(t, startInput(admin, testStore, "ik-1"))
	if err := f.end(ctx, s); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(time.Minute)
	got, err := f.m.RevokeDelegation(ctx, RevokeDelegationInput{SessionID: s.Session.ID, AdminID: governor, Reason: "事後撤銷"})
	if err != nil || got.Status != DelegationRevoked {
		t.Fatalf("事後撤銷 = %+v, %v", got, err)
	}
	if len(*ended) != 1 || (*ended)[0].EndReason != EndedByOperator {
		t.Fatalf("事後撤銷不重發、也不改結束原因：%+v", *ended)
	}
	if reason := f.storedEndReason(t, s.Session.ID); reason != string(EndedByOperator) {
		t.Fatalf("end_reason = %q", reason)
	}
}

func TestSweepLeavesLiveSessionsAlone(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	ended := f.collectEnded()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	s := f.start(t, startInput(admin, testStore, "ik-1"))
	f.now = f.now.Add(time.Minute)
	if n, err := f.m.SweepExpiredDelegations(ctx); err != nil || n != 0 || len(*ended) != 0 {
		t.Fatalf("進行中的 session 不被掃：%d, %v, %+v", n, err, *ended)
	}
	if got, _ := f.resolve(ctx, s, false); got.Status != DelegationActive {
		t.Fatalf("= %+v", got)
	}
}

func TestSummaryCountsChangesAndRevealsOfTheSession(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	ended := f.collectEnded()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	s := f.start(t, startInput(admin, testStore, "ik-1", model.CapabilityProductsRead, model.CapabilityProductsWrite, model.CapabilityOrdersRead))
	f.succeeded(t, operationInput(s.Session.ID, "ik-a"))
	f.succeeded(t, operationInput(s.Session.ID, "ik-b"))
	f.succeeded(t, model.OperationAuditInput{
		SessionID: s.Session.ID, Capability: model.CapabilityOrdersRead, Action: model.AuditOrderPIIReveal, ResourceType: model.ResourceOrder,
		ResourceID: "O123456789", RequestID: "req-pii", CorrelationID: "corr-pii",
	})
	f.failed(t, s.Session, operationInput(s.Session.ID, "ik-failed"))
	if err := f.end(ctx, s); err != nil {
		t.Fatal(err)
	}
	if len(*ended) != 1 {
		t.Fatalf("= %+v", *ended)
	}
	if e := (*ended)[0]; e.ChangeCount != 2 || e.RevealCount != 1 || e.ReadCount != 0 {
		t.Fatalf("計數只算成功的動作（寫入 2、揭露 1、讀取 0；失敗的不算）：%+v", e)
	}
}

func TestAdminOperationCountAndDefaultListExcludeSucceededReads(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	s := f.start(t, startInput(admin, testStore, "ik-1", model.CapabilityProductsRead, model.CapabilityProductsWrite))
	f.succeeded(t, operationInput(s.Session.ID, "ik-a"))
	read := func(key string) model.OperationAuditInput {
		return model.OperationAuditInput{
			SessionID: s.Session.ID, Capability: model.CapabilityProductsRead, Action: model.AuditProductRead, ResourceType: model.ResourceProduct,
			RequestID: "req-" + key, CorrelationID: "corr-" + key,
		}
	}
	for _, key := range []string{"r1", "r2", "r3"} {
		f.succeeded(t, read(key))
	}
	f.failed(t, s.Session, read("r4"))

	sum, err := f.m.DelegationSessionSummary(ctx, s.Session.ID)
	if err != nil || sum.OperationCount != 1 {
		t.Fatalf("admin 的操作數不含讀取：%+v, %v", sum, err)
	}
	page, err := f.m.DelegationAuditLogs(ctx, AuditLogFilter{SessionID: &s.Session.ID}, DelegationPaging[ids.AdminAuditLogID]{})
	if err != nil || page.Total != 2 || len(page.Logs) != 2 {
		t.Fatalf("預設清單不含成功的讀取、保留被拒的讀取：%+v, %v", page, err)
	}
	page, err = f.m.DelegationAuditLogs(ctx, AuditLogFilter{SessionID: &s.Session.ID, Action: model.AuditProductRead}, DelegationPaging[ids.AdminAuditLogID]{})
	if err != nil || page.Total != 4 {
		t.Fatalf("指定讀取動作時列出全部讀取：%+v, %v", page, err)
	}
	ended := f.collectEnded()
	if err := f.end(ctx, s); err != nil {
		t.Fatal(err)
	}
	if e := (*ended)[0]; e.ReadCount != 3 || e.ChangeCount != 1 {
		t.Fatalf("賣家面的讀取數不受影響：%+v", e)
	}
}

func TestStoreActivityShowsOnlyThatStoresSessionsAndActions(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	other := f.delegationAdmin(t, "other@hawkr.example", true)
	f.grant(t, admin, testStore)
	f.grant(t, other, idfixture.OffsetStore(testStore, 1))
	mine := f.start(t, startInput(admin, testStore, "ik-1", model.CapabilityProductsRead, model.CapabilityProductsWrite, model.CapabilityOrdersRead))
	theirs := f.start(t, startInput(other, idfixture.OffsetStore(testStore, 1), "ik-2", model.CapabilityProductsRead, model.CapabilityProductsWrite))
	f.succeeded(t, operationInput(mine.Session.ID, "ik-a"))
	f.succeeded(t, model.OperationAuditInput{
		SessionID: mine.Session.ID, Capability: model.CapabilityOrdersRead, Action: model.AuditOrderPIIReveal, ResourceType: model.ResourceOrder,
		ResourceID: "O123456789", RequestID: "req-pii", CorrelationID: "corr-pii",
	})
	f.succeeded(t, operationInput(theirs.Session.ID, "ik-b"))
	if err := f.end(ctx, mine); err != nil {
		t.Fatal(err)
	}

	page, err := f.m.StoreDelegationSessions(ctx, testStore, DelegationPaging[ids.DelegationSessionID]{})
	if err != nil || len(page.Sessions) != 1 || page.Sessions[0].ID != mine.Session.ID {
		t.Fatalf("只列本店的 session：%+v, %v", page, err)
	}
	got := page.Sessions[0]
	if got.AdminName == "" || got.Reason != ReasonSellerRequest || got.CaseReference != "HK-2026-0927" || got.EndedAt == nil ||
		got.EndReason != EndedByOperator || got.Active || got.ChangeCount != 1 || got.RevealCount != 1 {
		t.Fatalf("session = %+v", got)
	}
	if page, err := f.m.StoreDelegationSessions(ctx, idfixture.OffsetStore(testStore, 1), DelegationPaging[ids.DelegationSessionID]{}); err != nil || len(page.Sessions) != 1 || page.Sessions[0].ID != theirs.Session.ID || !page.Sessions[0].Active {
		t.Fatalf("別家店看到自己的：%+v, %v", page, err)
	}
	if page, err := f.m.StoreDelegationSessions(ctx, idfixture.OffsetStore(testStore, 2), DelegationPaging[ids.DelegationSessionID]{}); err != nil || len(page.Sessions) != 0 {
		t.Fatalf("沒有代行的店家是空清單：%+v, %v", page, err)
	}

	actions, err := f.m.StoreDelegationActions(ctx, testStore, mine.Session.ID, DelegationPaging[ids.AdminAuditLogID]{})
	if err != nil || len(actions.Actions) != 2 {
		t.Fatalf("動作含揭露：%+v, %v", actions, err)
	}
	seen := map[AuditAction]bool{}
	for _, a := range actions.Actions {
		seen[a.Action] = true
	}
	if !seen[AuditProductUpdate] || !seen[AuditOrderPIIReveal] {
		t.Fatalf("動作 = %+v", actions.Actions)
	}
	_, err = f.m.StoreDelegationActions(ctx, testStore, theirs.Session.ID, DelegationPaging[ids.AdminAuditLogID]{})
	wantDenial(t, err, DenialSessionNotFound)
	_, err = f.m.StoreDelegationActions(ctx, idfixture.OffsetStore(testStore, 1), mine.Session.ID, DelegationPaging[ids.AdminAuditLogID]{})
	wantDenial(t, err, DenialSessionNotFound)
}

func TestStoreActivityPagesWithTokensNewestFirst(t *testing.T) {
	ctx := context.Background()
	f := setup(t)
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	var started []ids.DelegationSessionID
	for i := range 3 {
		s := f.start(t, startInput(admin, testStore, "ik-"+string(rune('a'+i))))
		started = append(started, s.Session.ID)
		f.succeeded(t, operationInput(s.Session.ID, "ia-"+string(rune('a'+i))))
		f.now = f.now.Add(time.Minute)
		if err := f.end(ctx, s); err != nil {
			t.Fatal(err)
		}
		f.now = f.now.Add(time.Minute)
	}
	var got []ids.DelegationSessionID
	p := DelegationPaging[ids.DelegationSessionID]{PageSize: 2}
	for range 5 {
		page, err := f.m.StoreDelegationSessions(ctx, testStore, p)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range page.Sessions {
			got = append(got, s.ID)
		}
		if page.Next == nil {
			break
		}
		p.After = page.Next
	}
	if len(got) != 3 || got[0] != started[2] || got[1] != started[1] || got[2] != started[0] {
		t.Fatalf("新到舊、不重不漏：%v，要 %v 反序", got, started)
	}
}

func TestEndingASessionKeepsItsExpiry(t *testing.T) {
	for name, end := range map[string]func(*fixture, context.Context, issuedSession) error{
		"sign-out": func(f *fixture, ctx context.Context, s issuedSession) error {
			return f.m.EndDelegationsOfAdmin(ctx, s.Session.Actor.AdminID)
		},
		"store unavailable": func(f *fixture, ctx context.Context, s issuedSession) error {
			return f.db.InTx(ctx, func(ctx context.Context) error {
				return f.m.OnStoreSuspended(ctx, seller.StoreSuspended{StoreID: s.Session.Target.StoreID})
			})
		},
		"own end": func(f *fixture, ctx context.Context, s issuedSession) error {
			return f.end(ctx, s)
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			f := setup(t)
			admin := f.delegationAdmin(t, "ops@hawkr.example", true)
			f.grant(t, admin, testStore)
			s := f.start(t, startInput(admin, testStore, "ik-1"))
			f.now = f.now.Add(time.Minute)

			if err := end(f, ctx, s); err != nil {
				t.Fatal(err)
			}
			got, err := f.m.DelegationSessionSummary(ctx, s.Session.ID)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Session.ExpiresAt.Equal(s.Session.ExpiresAt) {
				t.Fatalf("結束不改到期時間：%v，原值 %v", got.Session.ExpiresAt, s.Session.ExpiresAt)
			}
			if got.Session.Status == model.DelegationActive || got.Session.EndedAt == nil {
				t.Fatalf("結束後 = %+v", got.Session)
			}
			if again := f.start(t, startInput(admin, testStore, "ik-2")); again.Session.ID == s.Session.ID {
				t.Fatal("要建立新的 session")
			}
		})
	}
}
