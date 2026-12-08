package delegation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
)

type recorder struct {
	auditor
	got        []model.FailureAuditInput
	opsGot     []model.OperationAuditInput
	replayed   bool
	ran        bool
	noAuditRow bool
	recorded   []model.OperationAuditInput
	outcomes   []model.OperationOutcome
	lookupErr  error
}

func (r *recorder) RecordFailure(_ context.Context, in model.FailureAuditInput) error {
	r.got = append(r.got, in)
	return nil
}

type fixedSeller struct {
	store seller.Store
	err   error
}

func (s fixedSeller) Store(context.Context, int64) (seller.Store, error) { return s.store, s.err }

func storeIn(status seller.Status) seller.Store {
	var st seller.Store
	st.StoreID, st.AccountID, st.StoreName, st.Status, st.Sanctions = 5, 12, "梨山盛花園", status, seller.NoSanctions()
	st.Conditions = seller.Conditions{
		Derived: true, Active: status != seller.Closed, NotPendingDeletion: status != seller.PendingDeletion, KYCApproved: true, TransfersActive: true,
		StoreName: true, Logo: true, TownCode: true,
	}
	return st
}

func openStore() seller.Store   { return storeIn(seller.Active) }
func closedStore() seller.Store { return storeIn(seller.Closed) }
func notFound() error           { return apperr.NotFound("店家不存在") }

func failureReasonOf(d DelegationDenial) string { return DenialCodes()[d] }

func FailureReason(t *testing.T, cause error) string {
	t.Helper()
	c := model.FailureReasonOf(cause)
	if c == "" || c == model.FailureReasonInternal {
		t.Fatalf("%v 的失敗原因是 %q，預期拒絕的代碼", cause, c)
	}
	return c
}

func caller(status DelegationStatus, m DelegatedMethod, caps ...Capability) DelegatedCaller {
	return DelegatedCaller{
		Session: DelegationSession{ID: 7, Status: status, Capabilities: caps, Target: DelegationTarget{StoreID: 5}},
		Method:  m, CorrelationID: "trace-1", UserAgent: "ua",
	}
}

var (
	readMethod  = DelegatedMethod{Capability: CapabilityPostsRead, Action: AuditPostRead, Resource: ResourcePost}
	writeMethod = DelegatedMethod{Capability: CapabilityPostsWrite, Action: AuditPostCreate, Resource: ResourcePost}
)

func denialOf(t *testing.T, err error) DelegationDenial {
	t.Helper()
	d, ok := DelegationDenialOf(err)
	if !ok {
		t.Fatalf("err = %v，預期代行的拒絕", err)
	}
	return d.Denial
}

func newTestModule(rec *recorder, s Seller) *Module { return &Module{seller: s, audit: rec} }

func TestAuthorizeDelegatedRecordsAFailedRowForEveryDenial(t *testing.T) {
	for name, tc := range map[string]struct {
		c      DelegatedCaller
		denial DelegationDenial
	}{
		"缺能力":    {caller(DelegationActive, writeMethod, CapabilityPostsRead), DenialCapabilityDenied},
		"讀取缺能力":  {caller(DelegationActive, readMethod, CapabilityPostsWrite), DenialCapabilityDenied},
		"已撤銷":    {caller(DelegationRevoked, writeMethod, CapabilityPostsWrite), DenialSessionRevoked},
		"已到期或結束": {caller(DelegationExpired, readMethod, CapabilityPostsRead), DenialSessionExpired},
	} {
		rec := &recorder{}
		err := newTestModule(rec, fixedSeller{}).AuthorizeDelegated(t.Context(), tc.c)
		if denialOf(t, err) != tc.denial {
			t.Errorf("%s：%v，預期 %v", name, err, tc.denial)
		}
		if len(rec.got) != 1 {
			t.Fatalf("%s：FAILED 紀錄 %d 筆，預期 1", name, len(rec.got))
		}
		in := rec.got[0]
		if in.Session.ID != 7 || in.Capability != tc.c.Method.Capability || in.Action != tc.c.Method.Action || in.ResourceType != ResourcePost ||
			in.CorrelationID != "trace-1" || in.RequestID != "trace-1" || in.UserAgent != "ua" || FailureReason(t, in.Cause) != failureReasonOf(tc.denial) {
			t.Errorf("%s：FAILED 紀錄 = %+v", name, in)
		}
	}
}

func TestAuthorizeDelegatedLeavesAnAllowedRequestUnrecorded(t *testing.T) {
	rec := &recorder{}
	if err := newTestModule(rec, fixedSeller{}).AuthorizeDelegated(t.Context(), caller(DelegationActive, readMethod, CapabilityPostsRead)); err != nil {
		t.Fatal(err)
	}
	if len(rec.got) != 0 {
		t.Fatalf("放行的請求不該有 FAILED 紀錄：%+v", rec.got)
	}
}

func TestDelegatedReadRecordsDenialsAndSkipsTheRead(t *testing.T) {
	for name, tc := range map[string]struct {
		c      DelegatedCaller
		seller Seller
		denial DelegationDenial
	}{
		"店家已關閉": {caller(DelegationActive, readMethod, CapabilityPostsRead), fixedSeller{store: closedStore()}, DenialStoreClosed},
		"店家不存在": {caller(DelegationActive, readMethod, CapabilityPostsRead), fixedSeller{err: notFound()}, DenialStoreNotDelegable},
	} {
		rec := &recorder{}
		read := false
		err := newTestModule(rec, tc.seller).DelegatedRead(t.Context(), tc.c, func(context.Context, seller.Store) error { read = true; return nil })
		if denialOf(t, err) != tc.denial || read {
			t.Errorf("%s：%v（讀取執行 %v），預期 %v 且不執行", name, err, read, tc.denial)
		}
		if len(rec.got) != 1 || rec.got[0].Action != AuditPostRead || FailureReason(t, rec.got[0].Cause) != failureReasonOf(tc.denial) {
			t.Errorf("%s：FAILED 紀錄 = %+v", name, rec.got)
		}
	}
	rec := &recorder{}
	read := false
	if err := newTestModule(rec, fixedSeller{store: openStore()}).DelegatedRead(t.Context(), caller(DelegationActive, readMethod, CapabilityPostsRead),
		func(_ context.Context, st seller.Store) error { read = st.StoreID == 5; return nil }); err != nil || !read || len(rec.got) != 0 {
		t.Fatalf("成功的讀取：err=%v 讀到店家=%v FAILED 紀錄=%d，預期成功、拿到 session 的店家、不稽核", err, read, len(rec.got))
	}
	rec = &recorder{}
	boom := errors.New("not found")
	if err := newTestModule(rec, fixedSeller{store: openStore()}).DelegatedRead(t.Context(), caller(DelegationActive, readMethod, CapabilityPostsRead),
		func(context.Context, seller.Store) error { return boom }); !errors.Is(err, boom) || len(rec.got) != 0 {
		t.Fatalf("讀取的業務失敗：err=%v FAILED 紀錄=%d", err, len(rec.got))
	}
}

func (r *recorder) RecordOperation(_ context.Context, in model.OperationAuditInput, out model.OperationOutcome) error {
	r.recorded = append(r.recorded, in)
	r.outcomes = append(r.outcomes, out)
	return nil
}

func (r *recorder) LookupOperation(_ context.Context, in model.OperationAuditInput) (model.AuditLog, bool, error) {
	r.opsGot = append(r.opsGot, in)
	if r.lookupErr != nil {
		return model.AuditLog{}, false, r.lookupErr
	}
	if r.replayed || r.ran && !r.noAuditRow {
		id := "res-1"
		return model.AuditLog{ResourceID: &id, Replay: json.RawMessage(`{}`)}, true, nil
	}
	return model.AuditLog{}, false, nil
}

func TestDelegatedWriteChecksTheStoreBeforeTheWriteAndRecordsTheFailure(t *testing.T) {
	op := DelegatedOperation{RequestID: uuid.New(), Reason: "店家要求"}
	w := DelegatedWrite{Op: op, PayloadHash: "h", ResourceName: "預覽", ResourceID: "r-1"}
	rec := &recorder{}
	m := &Module{seller: fixedSeller{store: closedStore()}, audit: rec}
	did := false
	_, err := m.DelegatedWrite(t.Context(), caller(DelegationActive, writeMethod, CapabilityPostsWrite), w, func(context.Context, seller.Store, *delegatedactor.Actor) error {
		did = true
		return nil
	})
	if denialOf(t, err) != DenialStoreClosed || did {
		t.Fatalf("err=%v do=%v，預期 StoreClosed、do 不執行", err, did)
	}
	if len(rec.got) != 1 {
		t.Fatalf("FAILED 紀錄 %d 筆", len(rec.got))
	}
	if in := rec.got[0]; in.RequestID != op.RequestID.String() || in.OperationReason != "店家要求" || in.Action != AuditPostCreate || in.ResourceName != "預覽" || in.ResourceID != "r-1" {
		t.Errorf("FAILED 紀錄 = %+v", in)
	}
}

func TestDelegatedWriteChecksSessionAndCapabilityBeforeTheWrite(t *testing.T) {
	w := DelegatedWrite{Op: DelegatedOperation{RequestID: uuid.New(), Reason: "店家要求"}, PayloadHash: "h"}
	rec := &recorder{}
	m := &Module{seller: fixedSeller{store: openStore()}, audit: rec}
	did := false
	_, err := m.DelegatedWrite(t.Context(), caller(DelegationActive, writeMethod, CapabilityPostsRead), w, func(context.Context, seller.Store, *delegatedactor.Actor) error {
		did = true
		return nil
	})
	if denialOf(t, err) != DenialCapabilityDenied || did {
		t.Fatalf("err=%v do=%v，預期 CapabilityDenied、do 不執行", err, did)
	}
	if len(rec.got) != 1 || model.FailureReasonOf(rec.got[0].Cause) != failureReasonOf(DenialCapabilityDenied) {
		t.Fatalf("FAILED 紀錄 = %+v", rec.got)
	}
}

func TestDelegatedWriteReplayReturnsTheFirstResultWhateverTheStoreState(t *testing.T) {
	w := DelegatedWrite{Op: DelegatedOperation{RequestID: uuid.New(), Reason: "店家要求"}, PayloadHash: "h"}
	c := caller(DelegationActive, writeMethod, CapabilityPostsWrite)
	for name, st := range map[string]seller.Store{"可代行": openStore(), "已關閉": closedStore(), "等待刪除": storeIn(seller.PendingDeletion)} {
		rec := &recorder{replayed: true}
		did := false
		res, err := (&Module{seller: fixedSeller{store: st}, audit: rec}).DelegatedWrite(t.Context(), c, w, func(context.Context, seller.Store, *delegatedactor.Actor) error {
			did = true
			return nil
		})
		if err != nil || !res.Replayed || res.ResourceID != "res-1" || res.Store.StoreID != 5 || did {
			t.Fatalf("%s 的重送：%+v %v do=%v", name, res, err, did)
		}
		if len(rec.got) != 0 {
			t.Fatalf("%s：重送不該寫 FAILED：%+v", name, rec.got)
		}
	}
	rec := &recorder{replayed: true}
	if _, err := (&Module{seller: fixedSeller{err: notFound()}, audit: rec}).DelegatedWrite(t.Context(), c, w, nil); err == nil || len(rec.got) != 0 {
		t.Fatalf("店家不存在的重送：err=%v FAILED=%d", err, len(rec.got))
	}
}

func TestDelegatedWriteOpensNoTransactionAroundTheResourceWrite(t *testing.T) {
	op := DelegatedOperation{RequestID: uuid.New(), Reason: "店家要求", NotifySeller: true}
	v := int64(3)
	w := DelegatedWrite{Op: op, PayloadHash: "h", ResourceID: "r-1", Version: &v}
	rec := &recorder{}
	called := false
	res, err := (&Module{seller: fixedSeller{store: openStore()}, audit: rec}).DelegatedWrite(t.Context(), caller(DelegationActive, writeMethod, CapabilityPostsWrite), w,
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error {
			called = true
			rec.ran = true
			if _, ok := db.TxFrom(ctx); ok {
				t.Error("do 的 ctx 帶著 transaction：delegation 不得開外層 transaction")
			}
			a := actor
			if a == nil || a.SessionID != 7 || a.StoreID != 5 || a.RequestID != op.RequestID.String() || a.Reason != "店家要求" || !a.NotifySeller ||
				a.PayloadHash != auditPayloadHash(w) || a.ResourceVersionBefore == nil || *a.ResourceVersionBefore != 3 {
				t.Errorf("明確傳給 do 的代行者 = %+v", a)
			}
			if st.StoreID != 5 {
				t.Errorf("交給 do 的店家 = %d", st.StoreID)
			}
			return nil
		})
	if err != nil || !called || res.Replayed || res.ResourceID != "res-1" {
		t.Fatalf("res=%+v err=%v called=%v", res, err, called)
	}
}

func TestDelegatedWriteConvergesOnAConcurrentReplay(t *testing.T) {
	w := DelegatedWrite{Op: DelegatedOperation{RequestID: uuid.New(), Reason: "店家要求"}, PayloadHash: "h"}
	rec := &recorder{}
	res, err := (&Module{seller: fixedSeller{store: openStore()}, audit: rec}).DelegatedWrite(t.Context(), caller(DelegationActive, writeMethod, CapabilityPostsWrite), w,
		func(context.Context, seller.Store, *delegatedactor.Actor) error {
			rec.ran = true
			return fmt.Errorf("events：處理：%w", model.ErrOperationKeyTaken)
		})
	if err != nil || !res.Replayed || res.ResourceID != "res-1" || len(rec.got) != 0 {
		t.Fatalf("res=%+v err=%v FAILED=%d", res, err, len(rec.got))
	}
}

func TestDelegatedWriteWithoutAnAuditRowIsAnInternalError(t *testing.T) {
	w := DelegatedWrite{Op: DelegatedOperation{RequestID: uuid.New(), Reason: "店家要求"}, PayloadHash: "h"}
	rec := &recorder{noAuditRow: true}
	_, err := (&Module{seller: fixedSeller{store: openStore()}, audit: rec}).DelegatedWrite(t.Context(), caller(DelegationActive, writeMethod, CapabilityPostsWrite), w,
		func(context.Context, seller.Store, *delegatedactor.Actor) error { rec.ran = true; return nil })
	if err == nil || len(rec.got) != 1 {
		t.Fatalf("err=%v FAILED=%d", err, len(rec.got))
	}
}

func TestDelegatedWriteBusinessFailureRecordsAFailedRow(t *testing.T) {
	w := DelegatedWrite{Op: DelegatedOperation{RequestID: uuid.New(), Reason: "店家要求"}, PayloadHash: "h"}
	rec := &recorder{}
	boom := apperr.VersionConflict("版本衝突")
	_, err := (&Module{seller: fixedSeller{store: openStore()}, audit: rec}).DelegatedWrite(t.Context(), caller(DelegationActive, writeMethod, CapabilityPostsWrite), w,
		func(context.Context, seller.Store, *delegatedactor.Actor) error { return boom })
	if !errors.Is(err, boom) || len(rec.got) != 1 {
		t.Fatalf("err=%v FAILED=%d", err, len(rec.got))
	}
}

func TestDelegatedWriteRejectsAnEmptyPayloadHash(t *testing.T) {
	rec := &recorder{}
	w := DelegatedWrite{Op: DelegatedOperation{RequestID: uuid.New(), Reason: "店家要求", NotifySeller: true}}
	_, err := (&Module{seller: fixedSeller{store: openStore()}, audit: rec}).DelegatedWrite(t.Context(), caller(DelegationActive, writeMethod, CapabilityPostsWrite), w, nil)
	if denialOf(t, err) != DenialInvalidCommand || len(rec.opsGot) != 0 {
		t.Fatalf("err=%v 稽核寫入=%d，預期 INVALID_COMMAND 且沒有寫入", err, len(rec.opsGot))
	}
}

func TestDelegatedReadChecksTheSessionAndCapabilityItself(t *testing.T) {
	for name, tc := range map[string]struct {
		c      DelegatedCaller
		denial DelegationDenial
	}{
		"已撤銷": {caller(DelegationRevoked, readMethod, CapabilityPostsRead), DenialSessionRevoked},
		"缺能力": {caller(DelegationActive, readMethod, CapabilityPostsWrite), DenialCapabilityDenied},
	} {
		rec := &recorder{}
		read := false
		err := (&Module{seller: fixedSeller{store: openStore()}, audit: rec}).DelegatedRead(t.Context(), tc.c, func(context.Context, seller.Store) error { read = true; return nil })
		if denialOf(t, err) != tc.denial || read || len(rec.got) != 1 {
			t.Errorf("%s：err=%v 讀取=%v FAILED=%d", name, err, read, len(rec.got))
		}
	}
}

func TestAuditPayloadHashCoversTheReasonAndNotifySeller(t *testing.T) {
	base := DelegatedWrite{Op: DelegatedOperation{RequestID: uuid.New(), Reason: "原因", NotifySeller: true}, PayloadHash: "h"}
	h := auditPayloadHash(base)
	for name, w := range map[string]DelegatedWrite{
		"原因": {Op: DelegatedOperation{RequestID: base.Op.RequestID, Reason: "別的原因", NotifySeller: true}, PayloadHash: "h"},
		"通知": {Op: DelegatedOperation{RequestID: base.Op.RequestID, Reason: "原因", NotifySeller: false}, PayloadHash: "h"},
		"內容": {Op: base.Op, PayloadHash: "h2"},
	} {
		if auditPayloadHash(w) == h {
			t.Errorf("%s不同，雜湊卻相同", name)
		}
	}
	if auditPayloadHash(DelegatedWrite{Op: DelegatedOperation{RequestID: base.Op.RequestID, Reason: "  原因 ", NotifySeller: true}, PayloadHash: "h"}) != h {
		t.Error("首尾空白不算不同的原因")
	}
	ops := &recorder{}
	m := &Module{seller: fixedSeller{store: openStore()}, audit: ops}
	if _, err := m.DelegatedWrite(t.Context(), caller(DelegationActive, writeMethod, CapabilityPostsWrite), base, func(context.Context, seller.Store, *delegatedactor.Actor) error { ops.ran = true; return nil }); err != nil {
		t.Fatal(err)
	}
	for _, in := range ops.opsGot {
		if in.PayloadHash != h {
			t.Fatalf("交給稽核的雜湊 = %+v，預期 %s", in, h)
		}
	}
	if len(ops.opsGot) == 0 {
		t.Fatal("沒有交給稽核")
	}
}

func TestFailureIsRecordedEvenWhenTheRequestContextIsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var seen error
	var hasDeadline bool
	rec := &ctxRecorder{fn: func(c context.Context) { seen = c.Err(); _, hasDeadline = c.Deadline() }}
	m := &Module{seller: fixedSeller{store: openStore()}, audit: rec}
	m.recordFailure(ctx, caller(DelegationActive, writeMethod, CapabilityPostsWrite), DelegatedWrite{}, context.Canceled)
	if !rec.called || seen != nil || !hasDeadline {
		t.Fatalf("called=%v ctx.Err=%v deadline=%v，預期呼叫、未取消、有期限", rec.called, seen, hasDeadline)
	}
}

type ctxRecorder struct {
	auditor
	fn     func(context.Context)
	called bool
}

func (r *ctxRecorder) RecordFailure(ctx context.Context, _ model.FailureAuditInput) error {
	r.called = true
	r.fn(ctx)
	return nil
}

func TestStoreTriggersCancelSchedulesBeforeTouchingSessions(t *testing.T) {
	boom := errors.New("cancel failed")
	for name, trigger := range map[string]func(*Module) error{
		"StoreSuspended": func(m *Module) error { return m.OnStoreSuspended(t.Context(), seller.StoreSuspended{StoreID: 5}) },
		"StoreClosed":    func(m *Module) error { return m.OnStoreClosed(t.Context(), seller.StoreClosed{StoreID: 5}) },
		"StorePendingDeletion": func(m *Module) error {
			return m.OnStorePendingDeletion(t.Context(), seller.StorePendingDeletion{StoreID: 5})
		},
	} {
		var got int64
		m := &Module{cancelStoreSchedules: func(_ context.Context, id int64) error { got = id; return boom }}
		if err := trigger(m); !errors.Is(err, boom) || got != 5 {
			t.Errorf("%s：err=%v 取消的店家=%d，預期取消先執行並回傳它的錯誤", name, err, got)
		}
	}
}

func TestLegalOperationReason(t *testing.T) {
	for in, ok := range map[string]bool{"店家要求": true, "  店家要求 ": true, "": false, "   ": false, "a\x07b": false, "a\nb": false, strings.Repeat("字", 100): true, strings.Repeat("字", 101): false} {
		if _, got := model.LegalOperationReason(in); got != ok {
			t.Errorf("%q：%v，預期 %v", in, got, ok)
		}
	}
}

func TestDelegatedPayloadHashBindsEveryPart(t *testing.T) {
	a := DelegatedPayloadHash(AuditPostCreate, "x", 1)
	if a != DelegatedPayloadHash(AuditPostCreate, "x", 1) {
		t.Fatal("同樣的內容雜湊要相同")
	}
	for _, other := range [][]any{{AuditPostUpdate, "x", 1}, {AuditPostCreate, "y", 1}, {AuditPostCreate, "x", 2}} {
		if DelegatedPayloadHash(other...) == a {
			t.Errorf("%v 與原內容的雜湊相同", other)
		}
	}
}

func TestEveryDenialHasAFailureCode(t *testing.T) {
	codes := DenialCodes()
	for d := range DenialBizCodes() {
		c := codes[d]
		if c == "" {
			t.Errorf("%v 沒有 failure_reason 的代碼", d)
		}
		if back, ok := DenialOfCode(c); !ok || back != d {
			t.Errorf("代碼 %q 對不回 %v", c, d)
		}
	}
	if codes[DenialCapabilityDenied] != "CAPABILITY_DENIED" {
		t.Errorf("能力不足的代碼 = %q", codes[DenialCapabilityDenied])
	}
}

func TestFailureReasonOfClassifiesTheCause(t *testing.T) {
	wrapped := fmt.Errorf("wrap: %w", apperr.VersionConflict("版本過時"))
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"denial":              {model.Deny(model.DenialSessionRevoked, "x"), "SESSION_REVOKED"},
		"business reason":     {wrapped, "VERSION_CONFLICT"},
		"not found":           {apperr.NotFound("x"), "NOT_FOUND"},
		"invalid input":       {apperr.InvalidInput("x"), "INVALID_INPUT"},
		"failed precondition": {apperr.FailedPrecondition("x"), "FAILED_PRECONDITION"},
		"unavailable":         {apperr.Unavailable("x"), "UNAVAILABLE"},
		"plain error":         {errors.New("boom"), FailureReasonInternal},
		"nil":                 {nil, FailureReasonInternal},
	} {
		if got := model.FailureReasonOf(tc.err); got != tc.want || !model.LegalFailureReason(got) {
			t.Errorf("%s：%q，預期 %q（且符合 CHECK 格式）", name, got, tc.want)
		}
	}
}

func TestPostWriteSubscribersMapEachEventKindToItsAuditActionAndCapability(t *testing.T) {
	post := uuid.New()
	actor := &delegatedactor.Actor{
		SessionID: 7, StoreID: 5, RequestID: uuid.New().String(), Reason: "店家要求", NotifySeller: true, PayloadHash: "h",
	}
	at := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	snap := social.PostSnapshot{Post: social.Post{ID: post, StoreID: 5, Body: "  預覽  ", Version: 4}, PublishAt: &at}
	w := social.PostWritten{PostID: post, StoreID: 5, Preview: "  預覽  ", Version: 4, Actor: actor, Snapshot: snap}
	m := func(rec *recorder, st seller.Store) *Module {
		return &Module{seller: fixedSeller{store: st}, audit: rec}
	}
	type sub func(*Module, context.Context, social.PostWritten) error
	cases := []struct {
		name   string
		call   sub
		action AuditAction
		cap    Capability
	}{
		{"PostCreated", func(m *Module, c context.Context, w social.PostWritten) error {
			return m.OnPostCreated(c, social.PostCreated{PostWritten: w})
		}, AuditPostCreate, CapabilityPostsWrite},
		{"PostUpdated", func(m *Module, c context.Context, w social.PostWritten) error {
			return m.OnPostUpdated(c, social.PostUpdated{PostWritten: w})
		}, AuditPostUpdate, CapabilityPostsWrite},
		{"PostUnpublished", func(m *Module, c context.Context, w social.PostWritten) error {
			return m.OnPostUnpublished(c, social.PostUnpublished{PostWritten: w})
		}, AuditPostUnpublish, CapabilityPostsPublish},
		{"PostScheduled", func(m *Module, c context.Context, w social.PostWritten) error {
			return m.OnPostScheduled(c, social.PostScheduled{PostWritten: w})
		}, AuditPostSchedule, CapabilityPostsPublish},
		{"PostPublishRepeated", func(m *Module, c context.Context, w social.PostWritten) error {
			return m.OnPostPublishRepeated(c, social.PostPublishRepeated{PostWritten: w})
		}, AuditPostPublish, CapabilityPostsPublish},
		{"PostUnpublishRepeated", func(m *Module, c context.Context, w social.PostWritten) error {
			return m.OnPostUnpublishRepeated(c, social.PostUnpublishRepeated{PostWritten: w})
		}, AuditPostUnpublish, CapabilityPostsPublish},
		{"PostPublished", func(m *Module, c context.Context, w social.PostWritten) error {
			return m.OnPostPublished(c, social.PostPublished{PostID: w.PostID, StoreID: w.StoreID, Preview: w.Preview, Version: w.Version, Origin: social.OriginDirect, Actor: w.Actor, Snapshot: &w.Snapshot})
		}, AuditPostPublish, CapabilityPostsPublish},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recorder{}
			if err := tc.call(m(rec, openStore()), t.Context(), w); err != nil {
				t.Fatal(err)
			}
			if len(rec.recorded) != 1 || rec.recorded[0].ResourceID != post.String() || rec.recorded[0].ResourceName != "預覽" || rec.recorded[0].RequestID != actor.RequestID ||
				rec.recorded[0].Action != tc.action || rec.recorded[0].Capability != tc.cap || rec.recorded[0].ResourceType != ResourcePost || rec.recorded[0].SessionID != 7 ||
				rec.outcomes[0].VersionAfter != 4 {
				t.Fatalf("寫入的稽核 = %+v %+v，預期動作 %s 能力 %s", rec.recorded, rec.outcomes, tc.action, tc.cap)
			}
			got, err := ReplayedSnapshot[social.PostSnapshot](DelegatedWriteResult{Snapshot: rec.outcomes[0].Snapshot})
			if err != nil || got.Post.ID != post || got.Post.Body != snap.Post.Body || got.PublishAt == nil || !got.PublishAt.Equal(at) {
				t.Fatalf("稽核列的快照 = %+v %v，預期事件帶來的 %+v", got, err, snap)
			}

			bare := w
			bare.Snapshot = social.PostSnapshot{}
			rec = &recorder{}
			if err := tc.call(m(rec, openStore()), t.Context(), bare); err == nil || len(rec.recorded) != 0 {
				t.Errorf("沒有快照的代行寫入：err=%v 稽核=%d，預期拒絕", err, len(rec.recorded))
			}

			owner := w
			owner.Actor = nil
			rec = &recorder{}
			if err := tc.call(m(rec, openStore()), t.Context(), owner); err != nil || len(rec.recorded) != 0 {
				t.Errorf("店主的寫入（沒有代行者）：err=%v 稽核=%d，預期略過", err, len(rec.recorded))
			}

			wrongStore := w
			wrongStore.StoreID = 6
			rec = &recorder{}
			if err := tc.call(m(rec, openStore()), t.Context(), wrongStore); err == nil || len(rec.recorded) != 0 {
				t.Errorf("店家不一致：err=%v 稽核=%d", err, len(rec.recorded))
			}
			rec = &recorder{}
			err = tc.call(m(rec, closedStore()), t.Context(), w)
			if denialOf(t, err) != DenialStoreClosed || len(rec.recorded) != 0 {
				t.Errorf("店家已關閉：err=%v 稽核=%d", err, len(rec.recorded))
			}
		})
	}
}

var mediaUploadMethod = DelegatedMethod{Capability: CapabilityMediaUpload, Action: AuditMediaUpload, Resource: ResourceMedia}

func TestMediaUploadNeedsItsCapabilityAndLeavesNoSuccessAudit(t *testing.T) {
	for name, caps := range map[string][]Capability{
		"只有貼文與店面能力": {CapabilityPostsWrite, CapabilityStorefrontWrite},
		"只有讀取":      {CapabilityPostsRead, CapabilityStorefrontRead, CapabilityProductsRead},
	} {
		rec := &recorder{}
		err := newTestModule(rec, fixedSeller{store: openStore()}).AuthorizeDelegated(t.Context(), caller(DelegationActive, mediaUploadMethod, caps...))
		if denialOf(t, err) != DenialCapabilityDenied {
			t.Errorf("%s：%v，預期 DenialCapabilityDenied", name, err)
		}
		if len(rec.got) != 1 || rec.got[0].Action != AuditMediaUpload || rec.got[0].ResourceType != ResourceMedia || rec.got[0].Capability != CapabilityMediaUpload {
			t.Errorf("%s：FAILED 紀錄 = %+v", name, rec.got)
		}
		rec = &recorder{}
		ran := false
		err = newTestModule(rec, fixedSeller{store: openStore()}).DelegatedRead(t.Context(), caller(DelegationActive, mediaUploadMethod, caps...),
			func(context.Context, seller.Store) error { ran = true; return nil })
		if denialOf(t, err) != DenialCapabilityDenied || ran || len(rec.got) != 1 {
			t.Errorf("%s：DelegatedRead err=%v 執行=%v FAILED=%d，預期被拒、不執行、1 列 FAILED", name, err, ran, len(rec.got))
		}
	}
	rec := &recorder{}
	m := newTestModule(rec, fixedSeller{store: openStore()})
	c := caller(DelegationActive, mediaUploadMethod, CapabilityMediaUpload)
	ran := false
	if err := m.AuthorizeDelegated(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	if err := m.DelegatedRead(t.Context(), c, func(_ context.Context, st seller.Store) error { ran = st.StoreID == 5; return nil }); err != nil || !ran {
		t.Fatalf("有能力的上傳：err=%v 執行=%v", err, ran)
	}
	if len(rec.got) != 0 || len(rec.recorded) != 0 {
		t.Fatalf("成功的上傳不該有稽核：FAILED=%d 成功=%d", len(rec.got), len(rec.recorded))
	}
}
