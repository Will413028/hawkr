package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

type fakeRecheckOps struct {
	RecheckOperationStore

	ok       bool
	resolved []domain.MarkRecheckResult
	unres    []domain.MarkRecheckResult
	attempts []domain.UpdateRecheckAttempt
}

func (f *fakeRecheckOps) MarkRecheckResolved(_ context.Context, in domain.MarkRecheckResult) (bool, error) {
	f.resolved = append(f.resolved, in)
	return f.ok, nil
}

func (f *fakeRecheckOps) MarkRecheckUnresolved(_ context.Context, in domain.MarkRecheckResult) (bool, error) {
	f.unres = append(f.unres, in)
	return f.ok, nil
}

func (f *fakeRecheckOps) UpdateRecheckAttempt(_ context.Context, in domain.UpdateRecheckAttempt) (bool, error) {
	f.attempts = append(f.attempts, in)
	return f.ok, nil
}

func rcFixture(t *testing.T, casOK bool) (*Recheck, *fakeRecheckOps, *fakeAudit) {
	t.Helper()
	ops := &fakeRecheckOps{ok: casOK}
	audit := &fakeAudit{}
	now := func() time.Time { return adminNow }
	return NewRecheck(ops, nil, nil, nil, nil, nil, audit, nil, now), ops, audit
}

func rcOp(status string) domain.Operation {
	return domain.Operation{ID: 8001, Status: status}
}

func TestRecheck_ApplyDecision_RecordsHistory(t *testing.T) {
	uc, ops, audit := rcFixture(t, true)

	err := uc.applyDecision(context.Background(), rcOp("PROVIDER_STATUS_RECHECK"), RecheckDecision{
		Kind: RecheckResolved, NextStatus: "CANCELLED_BY_ADMIN", NextAttemptAt: adminNow,
	})
	if err != nil {
		t.Fatalf("applyDecision 失敗：%v", err)
	}
	if len(ops.resolved) != 1 {
		t.Fatalf("CAS 應被呼叫一次，實得 %d", len(ops.resolved))
	}
	if len(audit.entries) != 1 {
		t.Fatalf("I7：每一次 status 轉移都要有一列 history，實得 %d", len(audit.entries))
	}
	e := audit.entries[0]
	if derefString(e.FromStatus) != "PROVIDER_STATUS_RECHECK" || e.ToStatus != "CANCELLED_BY_ADMIN" {
		t.Fatalf("history 的 from/to 錯：%v -> %v", e.FromStatus, e.ToStatus)
	}
	if derefString(e.ReasonCode) != recheckReasonCode {
		t.Fatalf("reason_code 應為 %s，實得 %v", recheckReasonCode, e.ReasonCode)
	}
}

func TestRecheck_ApplyDecision_NoHistoryWhenCASFails(t *testing.T) {
	uc, _, audit := rcFixture(t, false)

	if err := uc.applyDecision(context.Background(), rcOp("PROVIDER_STATUS_RECHECK"), RecheckDecision{
		Kind: RecheckUnresolvedTerminal, NextStatus: "FAILED_UNKNOWN", NextAttemptAt: adminNow,
	}); err != nil {
		t.Fatalf("CAS rows=0 不是錯誤：%v", err)
	}
	if len(audit.entries) != 0 {
		t.Fatalf("CAS 未命中時不得寫 history，實得 %d 列", len(audit.entries))
	}
}

func TestRecheck_ApplyDecision_SelfLoopNotRecorded(t *testing.T) {
	uc, ops, audit := rcFixture(t, true)

	if err := uc.applyDecision(context.Background(), rcOp("PROVIDER_STATUS_RECHECK"), RecheckDecision{
		Kind: RecheckStillWaiting, NextStatus: "PROVIDER_STATUS_RECHECK", NextAttemptAt: adminNow,
	}); err != nil {
		t.Fatalf("自轉移不是錯誤：%v", err)
	}
	if len(ops.attempts) != 1 {
		t.Fatalf("狀態仍要寫回（next_attempt_at 是階梯的載體），實得 %d", len(ops.attempts))
	}
	if len(audit.entries) != 0 {
		t.Fatalf("自轉移不得寫 history，實得 %d 列", len(audit.entries))
	}
}

func TestRecheck_ApplyDecision_IllegalEdgeFailsLoud(t *testing.T) {
	uc, _, audit := rcFixture(t, true)

	err := uc.applyDecision(context.Background(), rcOp("SUCCEEDED"), RecheckDecision{
		Kind: RecheckResolved, NextStatus: "READY", NextAttemptAt: adminNow,
	})
	if err == nil {
		t.Fatal("SUCCEEDED -> READY 不在 M2 轉換表裡，必須回 error")
	}
	if len(audit.entries) != 0 {
		t.Fatalf("非法邊不得留痕，實得 %d 列", len(audit.entries))
	}
}

func TestRecheck_ClaimTransition_RecordsEntryIntoRecheckLoop(t *testing.T) {
	cases := []struct {
		name string
		from string
		want bool
	}{
		{"J22 強制最終查詢（ADM 取消在途）", "CANCEL_REQUESTED", true},
		{"J20 週期重查", "FAILED_UNKNOWN", true},
		{"J27 退避週期到期", "CANCEL_BLOCKED_UNKNOWN", true},
		{"J15 輪詢對的一半（刻意不記）", "WAITING_CONFIRMATION", false},
		{"J16 自轉移（租約回收）", "PROVIDER_STATUS_RECHECK", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			uc, _, audit := rcFixture(t, true)
			if err := uc.recordClaimTransition(context.Background(), 8001, c.from, adminNow); err != nil {
				t.Fatalf("recordClaimTransition(%s)：%v", c.from, err)
			}
			if !c.want {
				if len(audit.entries) != 0 {
					t.Fatalf("%s 不該留痕，實得 %d 列", c.from, len(audit.entries))
				}
				return
			}
			if len(audit.entries) != 1 {
				t.Fatalf("%s 應留 1 列（否則軌跡在這裡斷開），實得 %d", c.from, len(audit.entries))
			}
			e := audit.entries[0]
			if derefString(e.FromStatus) != c.from {
				t.Errorf("from = %v，want %s", e.FromStatus, c.from)
			}
			if e.ToStatus != "PROVIDER_STATUS_RECHECK" {
				t.Errorf("to = %s，want PROVIDER_STATUS_RECHECK", e.ToStatus)
			}
			if derefString(e.ReasonCode) != "INV_RECHECK_CLAIMED" {
				t.Errorf("reason_code = %v，want INV_RECHECK_CLAIMED —— "+
					"與 INV_RECHECK 分開才分得出「誰撿起來」與「對帳結論是什麼」", e.ReasonCode)
			}
			if e.ActorType != "SYSTEM" {
				t.Errorf("actor_type = %s，want SYSTEM", e.ActorType)
			}
		})
	}
}

func TestRecheck_ClaimTransition_RejectsEdgeNotInM2(t *testing.T) {
	uc, _, audit := rcFixture(t, true)
	if err := uc.recordClaimTransition(context.Background(), 8001, "SUCCEEDED", adminNow); err == nil {
		t.Fatal("fsm 不認得的邊應回 error")
	}
	if len(audit.entries) != 0 {
		t.Fatalf("不合法的邊不得留痕，實得 %d 列", len(audit.entries))
	}
}

type rcReconcileOps struct {
	RecheckOperationStore
	due       []domain.Operation
	claimOK   bool
	claimArgs []int64
}

func (f *rcReconcileOps) FetchPendingRechecks(context.Context, time.Time, int32) ([]domain.Operation, error) {
	return f.due, nil
}

func (f *rcReconcileOps) ClaimRecheck(_ context.Context, id int64, _, _ time.Time) (bool, error) {
	f.claimArgs = append(f.claimArgs, id)
	return f.claimOK, nil
}

type rcAllowanceSpy struct{ got []domain.Operation }

func (s *rcAllowanceSpy) ConfirmAllowance(_ context.Context, op domain.Operation) error {
	s.got = append(s.got, op)
	return nil
}

func TestRecheck_ReconcileSyncsStatusAfterClaim(t *testing.T) {
	ops := &rcReconcileOps{
		claimOK: true,
		due: []domain.Operation{{
			ID:            8101,
			Status:        "FAILED_UNKNOWN",
			OperationType: "ALLOWANCE",
		}},
	}
	spy := &rcAllowanceSpy{}
	audit := &fakeAudit{}
	uc := NewRecheck(ops, nil, nil, nil, nil, spy, audit, nil, func() time.Time { return adminNow })

	if err := uc.reconcileOperations(context.Background()); err != nil {
		t.Fatalf("reconcileOperations: %v", err)
	}
	if len(ops.claimArgs) != 1 {
		t.Fatalf("ClaimRecheck 應被呼叫一次，實得 %d", len(ops.claimArgs))
	}

	if len(spy.got) != 1 {
		t.Fatalf("ConfirmAllowance 應被呼叫一次，實得 %d", len(spy.got))
	}
	if got := spy.got[0].Status; got != "PROVIDER_STATUS_RECHECK" {
		t.Errorf("交給下游的 op.Status = %q，want PROVIDER_STATUS_RECHECK —— "+
			"用舊值會讓 fsm.CheckOperation 收到一條合併過的邊（X→Y），"+
			"多半不在 M2 表上 ⇒ 回 error ⇒ 整條 INV.rc 軸一列 history 都不寫", got)
	}

	if len(audit.entries) != 1 {
		t.Fatalf("claim 應留 1 列 history，實得 %d —— 少了它，軌跡上「進入重查迴圈」那一步整段消失",
			len(audit.entries))
	}
	e := audit.entries[0]
	if derefString(e.FromStatus) != "FAILED_UNKNOWN" || e.ToStatus != "PROVIDER_STATUS_RECHECK" {
		t.Errorf("history 的 from/to = %v -> %v，want FAILED_UNKNOWN -> PROVIDER_STATUS_RECHECK",
			e.FromStatus, e.ToStatus)
	}
	if derefString(e.ReasonCode) != "INV_RECHECK_CLAIMED" {
		t.Errorf("reason_code = %v，want INV_RECHECK_CLAIMED", e.ReasonCode)
	}
}
