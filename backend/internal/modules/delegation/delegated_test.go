package delegation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type recorder struct {
	auditor
	got        []model.FailureAuditInput
	ran        bool
	noAuditRow bool
	recorded   []model.OperationAuditInput
	outcomes   []model.OperationOutcome
	replays    []model.OperationAuditInput
	auditID    ids.AdminAuditLogID
}

func (r *recorder) RecordFailure(_ context.Context, in model.FailureAuditInput) error {
	r.got = append(r.got, in)
	return nil
}

type fixedSeller struct {
	store seller.Store
	err   error
}

func (s fixedSeller) Store(context.Context, ids.StoreID) (seller.Store, error) { return s.store, s.err }

func storeIn(status seller.Status) seller.Store {
	var st seller.Store
	st.StoreID, st.AccountID, st.StoreName, st.Status, st.Sanctions = idfixture.Store(5), idfixture.Account(12), "梨山盛花園", status, seller.NoSanctions()
	st.Conditions = seller.Conditions{
		Derived: true, Active: status != seller.Closed, NotClosing: status != seller.Closing, KYCApproved: true, TransfersActive: true,
		StoreName: true, Logo: true, Address: true,
	}
	return st
}

func openStore() seller.Store   { return storeIn(seller.Active) }
func closedStore() seller.Store { return storeIn(seller.Closed) }
func notFound() error           { return apperr.DeveloperOnly(apperr.KindNotFound, "store not found") }

func failureReasonOf(d DelegationDenial) string { return DenialCodes()[d] }

func FailureReason(t *testing.T, cause error) string {
	t.Helper()
	c := model.FailureReasonOf(cause)
	if c == "" || c == model.FailureReasonInternal {
		t.Fatalf("%v 的失敗原因是 %q，預期拒絕的代碼", cause, c)
	}
	return c
}

var testSessionID = ids.MustParse[ids.DelegationSessionID]("0196a2b0-0000-7000-8000-000000000007")

func caller(status DelegationStatus, m DelegatedMethod, caps ...Capability) DelegatedCaller {
	return DelegatedCaller{
		Session: DelegationSession{ID: testSessionID, Status: status, Capabilities: caps, Target: DelegationTarget{StoreID: idfixture.Store(5)}},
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

func newTestModule(rec *recorder, s sellerStores) *Module {
	return &Module{logger: slog.New(slog.DiscardHandler), seller: s, audit: rec, newID: uuid.New}
}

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
		if in.Session.ID != testSessionID || in.Capability != tc.c.Method.Capability || in.Action != tc.c.Method.Action || in.ResourceType != ResourcePost ||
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
		seller sellerStores
		denial DelegationDenial
	}{
		"店家已關閉": {caller(DelegationActive, readMethod, CapabilityPostsRead), fixedSeller{store: closedStore()}, DenialStoreClosed},
		"店家不存在": {caller(DelegationActive, readMethod, CapabilityPostsRead), fixedSeller{err: notFound()}, DenialStoreNotDelegable},
	} {
		rec := &recorder{}
		read := false
		err := runDelegatedRead(newTestModule(rec, tc.seller), t.Context(), tc.c, "", func(context.Context, seller.Store) error { read = true; return nil })
		if denialOf(t, err) != tc.denial || read {
			t.Errorf("%s：%v（讀取執行 %v），預期 %v 且不執行", name, err, read, tc.denial)
		}
		if len(rec.got) != 1 || rec.got[0].Action != AuditPostRead || FailureReason(t, rec.got[0].Cause) != failureReasonOf(tc.denial) {
			t.Errorf("%s：FAILED 紀錄 = %+v", name, rec.got)
		}
	}
	rec := &recorder{}
	read := false
	if err := runDelegatedRead(newTestModule(rec, fixedSeller{store: openStore()}), t.Context(), caller(DelegationActive, readMethod, CapabilityPostsRead), "post-9",
		func(_ context.Context, st seller.Store) error { read = st.StoreID == idfixture.Store(5); return nil }); err != nil || !read || len(rec.got) != 0 {
		t.Fatalf("成功的讀取：err=%v 讀到店家=%v FAILED 紀錄=%d，預期成功、拿到 session 的店家、沒有失敗紀錄", err, read, len(rec.got))
	}
	if len(rec.recorded) != 1 || rec.recorded[0].Action != AuditPostRead || rec.recorded[0].RequestID != "trace-1" || rec.recorded[0].ResourceID != "post-9" {
		t.Fatalf("成功的讀取要寫一列稽核（動作 POST_READ、請求代碼取自 correlation）：%+v", rec.recorded)
	}
}

func TestDelegatedReadRecordsAFailedRowNamingTheResource(t *testing.T) {
	reveal := DelegatedMethod{Capability: CapabilityOrdersRead, Action: AuditOrderPIIReveal, Resource: ResourceOrder}
	view := DelegatedMethod{Capability: CapabilityOrdersRead, Action: AuditOrderRead, Resource: ResourceOrder}
	boom := apperr.DeveloperOnly(apperr.KindNotFound, "not found")
	for name, method := range map[string]DelegatedMethod{"查詢": view, "揭露": reveal} {
		rec := &recorder{}
		err := runDelegatedRead(newTestModule(rec, fixedSeller{store: openStore()}), t.Context(), caller(DelegationActive, method, CapabilityOrdersRead), "O9",
			func(context.Context, seller.Store) error { return boom })
		if !errors.Is(err, boom) || len(rec.recorded) != 0 || len(rec.got) != 1 {
			t.Fatalf("%s：err=%v 成功稽核=%d FAILED=%d", name, err, len(rec.recorded), len(rec.got))
		}
		if in := rec.got[0]; in.ResourceID != "O9" || in.Action != method.Action || !errors.Is(in.Cause, boom) {
			t.Errorf("%s：FAILED 紀錄 = %+v", name, in)
		}
	}
	upload := &recorder{}
	if err := runDelegatedRead(newTestModule(upload, fixedSeller{store: openStore()}), t.Context(), caller(DelegationActive, mediaUploadMethod, mediaUploadMethod.Capability), "",
		func(context.Context, seller.Store) error { return boom }); !errors.Is(err, boom) || len(upload.got) != 0 {
		t.Fatalf("上傳自己失敗：err=%v FAILED=%+v，預期只記拒絕", err, upload.got)
	}
	rec := &recorder{}
	err := runDelegatedRead(newTestModule(rec, fixedSeller{store: closedStore()}), t.Context(), caller(DelegationActive, view, CapabilityOrdersRead), "O9",
		func(context.Context, seller.Store) error { return nil })
	if denialOf(t, err) != DenialStoreClosed || len(rec.got) != 1 || rec.got[0].ResourceID != "O9" {
		t.Fatalf("店家關閉：err=%v FAILED=%+v", err, rec.got)
	}
}

func (r *recorder) RecordOperation(_ context.Context, in model.OperationAuditInput, out model.OperationOutcome) error {
	r.recorded = append(r.recorded, in)
	r.outcomes = append(r.outcomes, out)
	return nil
}

func (r *recorder) SucceededOperationExists(_ context.Context, id ids.AdminAuditLogID) (bool, error) {
	r.auditID = id
	return r.ran && !r.noAuditRow, nil
}

func (r *recorder) PurgeExpired(context.Context) (int64, error) { return 0, nil }

func (r *recorder) RecordReplay(_ context.Context, in model.OperationAuditInput) error {
	r.replays = append(r.replays, in)
	return nil
}

func TestDelegatedWriteRechecksTheStoreBeforeTheWriteAndLeavesTheFailureAuditToTheCaller(t *testing.T) {
	w := DelegatedWrite{RequestID: uuid.New(), ResourceName: "預覽", ResourceID: "r-1"}
	rec := &recorder{}
	did := false
	err := runDelegatedWrite(&Module{logger: slog.New(slog.DiscardHandler), seller: fixedSeller{store: closedStore()}, audit: rec, newID: uuid.New}, t.Context(), caller(DelegationActive, writeMethod, CapabilityPostsWrite), w,
		func(context.Context, seller.Store, *delegatedactor.Actor) error { did = true; return nil })
	if denialOf(t, err) != DenialStoreClosed || did || len(rec.got) != 0 {
		t.Fatalf("err=%v do=%v FAILED=%d，預期 StoreClosed、do 不執行、稽核交給呼叫端", err, did, len(rec.got))
	}
}

func TestDelegatedWriteRechecksSessionAndCapabilityBeforeTheWrite(t *testing.T) {
	w := DelegatedWrite{RequestID: uuid.New()}
	rec := &recorder{}
	did := false
	err := runDelegatedWrite(&Module{logger: slog.New(slog.DiscardHandler), seller: fixedSeller{store: openStore()}, audit: rec, newID: uuid.New}, t.Context(), caller(DelegationActive, writeMethod, CapabilityPostsRead), w,
		func(context.Context, seller.Store, *delegatedactor.Actor) error { did = true; return nil })
	if denialOf(t, err) != DenialCapabilityDenied || did || len(rec.got) != 0 {
		t.Fatalf("err=%v do=%v FAILED=%d，預期 CapabilityDenied、do 不執行", err, did, len(rec.got))
	}
}

func TestCheckDelegatedChecksSessionCapabilityAndStore(t *testing.T) {
	for name, tc := range map[string]struct {
		m      *Module
		c      DelegatedCaller
		denial DelegationDenial
	}{
		"已撤銷":  {&Module{logger: slog.New(slog.DiscardHandler), seller: fixedSeller{store: openStore()}}, caller(DelegationRevoked, writeMethod, CapabilityPostsWrite), DenialSessionRevoked},
		"缺能力":  {&Module{logger: slog.New(slog.DiscardHandler), seller: fixedSeller{store: openStore()}}, caller(DelegationActive, writeMethod, CapabilityPostsRead), DenialCapabilityDenied},
		"店家關閉": {&Module{logger: slog.New(slog.DiscardHandler), seller: fixedSeller{store: closedStore()}}, caller(DelegationActive, writeMethod, CapabilityPostsWrite), DenialStoreClosed},
	} {
		if err := tc.m.CheckDelegated(t.Context(), tc.c); denialOf(t, err) != tc.denial {
			t.Errorf("%s：%v，預期 %v", name, err, tc.denial)
		}
	}
	if err := (&Module{logger: slog.New(slog.DiscardHandler), seller: fixedSeller{store: openStore()}}).CheckDelegated(t.Context(), caller(DelegationActive, writeMethod, CapabilityPostsWrite)); err != nil {
		t.Fatalf("可代行：%v", err)
	}
}

func TestDelegatedWritePassesTheActorAndReturnsThisWritesAuditRow(t *testing.T) {
	op := uuid.New()
	v := int64(3)
	w := DelegatedWrite{RequestID: op, ResourceID: "r-1", Version: &v}
	rec := &recorder{}
	id := uuid.New()
	called := false
	err := runDelegatedWrite(&Module{logger: slog.New(slog.DiscardHandler), seller: fixedSeller{store: openStore()}, audit: rec, newID: func() uuid.UUID { return id }}, t.Context(), caller(DelegationActive, writeMethod, CapabilityPostsWrite), w,
		func(_ context.Context, st seller.Store, actor *delegatedactor.Actor) error {
			called = true
			rec.ran = true
			a := actor
			if a == nil || a.SessionID != testSessionID || a.StoreID != idfixture.Store(5) || a.RequestID != op.String() ||
				a.AuditID.UUID() != id || a.ResourceVersionBefore == nil || *a.ResourceVersionBefore != 3 {
				t.Errorf("明確傳給 do 的代行者 = %+v", a)
			}
			if st.StoreID != idfixture.Store(5) {
				t.Errorf("交給 do 的店家 = %s", st.StoreID)
			}
			return nil
		})
	if err != nil || !called || rec.auditID.UUID() != id {
		t.Fatalf("確認的稽核列=%s err=%v called=%v", rec.auditID, err, called)
	}
}

func TestDelegatedWriteWithoutAnAuditRowIsAnInternalError(t *testing.T) {
	w := DelegatedWrite{RequestID: uuid.New()}
	rec := &recorder{noAuditRow: true}
	err := runDelegatedWrite(&Module{logger: slog.New(slog.DiscardHandler), seller: fixedSeller{store: openStore()}, audit: rec, newID: uuid.New}, t.Context(), caller(DelegationActive, writeMethod, CapabilityPostsWrite), w,
		func(context.Context, seller.Store, *delegatedactor.Actor) error { rec.ran = true; return nil })
	if err == nil || apperr.KindOf(err) != apperr.KindInternal {
		t.Fatalf("err=%v，預期內部錯誤", err)
	}
}

func TestRecordDelegatedFailureAndReplayEachWriteOneRow(t *testing.T) {
	rec := &recorder{}
	m := &Module{logger: slog.New(slog.DiscardHandler), seller: fixedSeller{store: openStore()}, audit: rec}
	op := uuid.New()
	w := DelegatedWrite{RequestID: op, ResourceName: "預覽"}
	c := caller(DelegationActive, writeMethod, CapabilityPostsWrite)
	m.RecordDelegatedFailure(t.Context(), c, w, apperr.DeveloperOnly(apperr.KindVersionConflict, "version conflict"))
	if err := m.RecordDelegatedReplay(t.Context(), c, w); err != nil {
		t.Fatal(err)
	}
	if len(rec.got) != 1 || rec.got[0].RequestID != op.String() || rec.got[0].Action != AuditPostCreate {
		t.Fatalf("FAILED 紀錄 = %+v", rec.got)
	}
	if len(rec.replays) != 1 || rec.replays[0].RequestID != op.String() {
		t.Fatalf("重送紀錄 = %+v", rec.replays)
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
		err := runDelegatedRead(&Module{logger: slog.New(slog.DiscardHandler), seller: fixedSeller{store: openStore()}, audit: rec}, t.Context(), tc.c, "", func(context.Context, seller.Store) error { read = true; return nil })
		if denialOf(t, err) != tc.denial || read || len(rec.got) != 1 {
			t.Errorf("%s：err=%v 讀取=%v FAILED=%d", name, err, read, len(rec.got))
		}
	}
}

func TestFailureIsRecordedEvenWhenTheRequestContextIsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var seen error
	var hasDeadline bool
	rec := &ctxRecorder{fn: func(c context.Context) { seen = c.Err(); _, hasDeadline = c.Deadline() }}
	m := &Module{logger: slog.New(slog.DiscardHandler), seller: fixedSeller{store: openStore()}, audit: rec}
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
		"StoreSuspended": func(m *Module) error {
			return m.OnStoreSuspended(t.Context(), seller.StoreSuspended{StoreID: idfixture.Store(5)})
		},
		"StoreClosed": func(m *Module) error {
			return m.OnStoreClosed(t.Context(), seller.StoreClosed{StoreID: idfixture.Store(5)})
		},
		"StoreClosing": func(m *Module) error {
			return m.OnStoreClosing(t.Context(), seller.StoreClosing{StoreID: idfixture.Store(5)})
		},
	} {
		var got ids.StoreID
		m := &Module{logger: slog.New(slog.DiscardHandler), cancelStoreSchedules: func(_ context.Context, id ids.StoreID) error { got = id; return boom }}
		if err := trigger(m); !errors.Is(err, boom) || got != idfixture.Store(5) {
			t.Errorf("%s：err=%v 取消的店家=%s，預期取消先執行並回傳它的錯誤", name, err, got)
		}
	}
}

func TestEveryDenialHasAFailureCode(t *testing.T) {
	codes := DenialCodes()
	for d := DenialInvalidCommand; d <= model.DenialStoreClosed; d++ {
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
	wrapped := fmt.Errorf("wrap: %w", apperr.DeveloperOnly(apperr.KindVersionConflict, "stale version"))
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"denial":              {model.DenyDeveloper(model.DenialSessionRevoked, "x"), "SESSION_REVOKED"},
		"business reason":     {wrapped, "VERSION_CONFLICT"},
		"not found":           {apperr.DeveloperOnly(apperr.KindNotFound, "x"), "NOT_FOUND"},
		"invalid input":       {apperr.DeveloperOnly(apperr.KindInvalidInput, "x"), "INVALID_INPUT"},
		"failed precondition": {apperr.DeveloperOnly(apperr.KindFailedPrecondition, "x"), "FAILED_PRECONDITION"},
		"unavailable":         {apperr.DeveloperOnly(apperr.KindUnavailable, "x"), "UNAVAILABLE"},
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
		SessionID: testSessionID, StoreID: idfixture.Store(5), RequestID: uuid.New().String(),
	}
	w := social.PostWritten{PostID: post, StoreID: idfixture.Store(5), Preview: "  預覽  ", Version: 4, Actor: actor}
	m := func(rec *recorder, st seller.Store) *Module {
		return &Module{logger: slog.New(slog.DiscardHandler), seller: fixedSeller{store: st}, audit: rec}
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
		{"PostUnscheduled", func(m *Module, c context.Context, w social.PostWritten) error {
			return m.OnPostUnscheduled(c, social.PostUnscheduled{PostWritten: w})
		}, AuditPostScheduleCancel, CapabilityPostsPublish},
		{"PostUnscheduleRepeated", func(m *Module, c context.Context, w social.PostWritten) error {
			return m.OnPostUnscheduleRepeated(c, social.PostUnscheduleRepeated{PostWritten: w})
		}, AuditPostScheduleCancel, CapabilityPostsPublish},
		{"PostDeleted", func(m *Module, c context.Context, w social.PostWritten) error {
			return m.OnPostDeleted(c, social.PostDeleted{PostWritten: w})
		}, AuditPostDelete, CapabilityPostsDelete},
		{"PostPublishRepeated", func(m *Module, c context.Context, w social.PostWritten) error {
			return m.OnPostPublishRepeated(c, social.PostPublishRepeated{PostWritten: w})
		}, AuditPostPublish, CapabilityPostsPublish},
		{"PostUnpublishRepeated", func(m *Module, c context.Context, w social.PostWritten) error {
			return m.OnPostUnpublishRepeated(c, social.PostUnpublishRepeated{PostWritten: w})
		}, AuditPostUnpublish, CapabilityPostsPublish},
		{"PostPublished", func(m *Module, c context.Context, w social.PostWritten) error {
			return m.OnPostPublished(c, social.PostPublished{PostID: w.PostID, StoreID: w.StoreID, Preview: w.Preview, Version: w.Version, Origin: social.OriginDirect, Actor: w.Actor})
		}, AuditPostPublish, CapabilityPostsPublish},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recorder{}
			if err := tc.call(m(rec, openStore()), t.Context(), w); err != nil {
				t.Fatal(err)
			}
			if len(rec.recorded) != 1 || rec.recorded[0].ResourceID != post.String() || rec.recorded[0].ResourceName != "預覽" || rec.recorded[0].RequestID != actor.RequestID ||
				rec.recorded[0].Action != tc.action || rec.recorded[0].Capability != tc.cap || rec.recorded[0].ResourceType != ResourcePost || rec.recorded[0].SessionID != testSessionID ||
				rec.outcomes[0].VersionAfter != 4 {
				t.Fatalf("寫入的稽核 = %+v %+v，預期動作 %s 能力 %s", rec.recorded, rec.outcomes, tc.action, tc.cap)
			}
			owner := w
			owner.Actor = nil
			rec = &recorder{}
			if err := tc.call(m(rec, openStore()), t.Context(), owner); err != nil || len(rec.recorded) != 0 {
				t.Errorf("店主的寫入（沒有代行者）：err=%v 稽核=%d，預期略過", err, len(rec.recorded))
			}

			wrongStore := w
			wrongStore.StoreID = idfixture.Store(6)
			rec = &recorder{}
			if err := tc.call(m(rec, openStore()), t.Context(), wrongStore); err == nil || len(rec.recorded) != 0 {
				t.Errorf("店家不一致：err=%v 稽核=%d", err, len(rec.recorded))
			}
			rec = &recorder{}
			err := tc.call(m(rec, closedStore()), t.Context(), w)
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
		err = runDelegatedRead(newTestModule(rec, fixedSeller{store: openStore()}), t.Context(), caller(DelegationActive, mediaUploadMethod, caps...), "",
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
	if err := runDelegatedRead(m, t.Context(), c, "", func(_ context.Context, st seller.Store) error { ran = st.StoreID == idfixture.Store(5); return nil }); err != nil || !ran {
		t.Fatalf("有能力的上傳：err=%v 執行=%v", err, ran)
	}
	if len(rec.got) != 0 || len(rec.recorded) != 0 {
		t.Fatalf("成功的上傳不該有稽核：FAILED=%d 成功=%d", len(rec.got), len(rec.recorded))
	}
}

type failingRecorder struct{ *recorder }

func (failingRecorder) RecordOperation(context.Context, model.OperationAuditInput, model.OperationOutcome) error {
	return errors.New("audit down")
}

func TestDelegatedReadAuditsAPIIRevealAndFailsWhenItCannot(t *testing.T) {
	reveal := DelegatedMethod{Capability: CapabilityOrdersRead, Action: AuditOrderPIIReveal, Resource: ResourceOrder}
	c := caller(DelegationActive, reveal, CapabilityOrdersRead)
	read := func(context.Context, seller.Store) error { return nil }
	rec := &recorder{}
	if err := runDelegatedRead(newTestModule(rec, fixedSeller{store: openStore()}), t.Context(), c, "O1", read); err != nil {
		t.Fatal(err)
	}
	if len(rec.recorded) != 1 || rec.recorded[0].Action != AuditOrderPIIReveal || rec.recorded[0].ResourceID != "O1" {
		t.Fatalf("a reveal writes one audit row naming the order: %+v", rec.recorded)
	}
	m := &Module{logger: slog.New(slog.DiscardHandler), seller: fixedSeller{store: openStore()}, audit: failingRecorder{&recorder{}}, newID: uuid.New}
	if err := runDelegatedRead(m, t.Context(), c, "O1", read); err == nil {
		t.Fatal("a reveal that cannot be audited must fail")
	}
}

func TestAScheduleNamingANumericSessionIsDeniedWithoutReadingAnySession(t *testing.T) {
	for _, ref := range []string{"7", "2701445588392001", "", "{" + testSessionID.String() + "}"} {
		allowed, err := (&Module{logger: slog.New(slog.DiscardHandler)}).mayPublish(t.Context(), ref, idfixture.Store(5))
		if allowed || err != nil {
			t.Errorf("%q：allowed=%v err=%v，預期排程授權失效", ref, allowed, err)
		}
	}
}

func TestOrderShippedLeavesOneAuditRowForADelegateAndNoneForTheOwner(t *testing.T) {
	actor := &delegatedactor.Actor{SessionID: testSessionID, AdminID: idfixture.Admin(1), StoreID: idfixture.Store(5), RequestID: uuid.New().String()}
	shipped := ordering.OrderShipped{OrderNo: "O1", StoreID: idfixture.Store(5), TrackingNo: "TRK1", Actor: actor}
	rec := &recorder{}
	m := newTestModule(rec, fixedSeller{store: openStore()})
	if err := m.OnOrderShipped(t.Context(), shipped); err != nil {
		t.Fatal(err)
	}
	if len(rec.recorded) != 1 || rec.recorded[0].Action != AuditOrderShip || rec.recorded[0].Capability != CapabilityOrdersFulfill ||
		rec.recorded[0].ResourceType != ResourceOrder || rec.recorded[0].ResourceID != "O1" || rec.recorded[0].ResourceName != "O1" || rec.recorded[0].RequestID != actor.RequestID {
		t.Fatalf("audit = %+v", rec.recorded)
	}
	if len(rec.outcomes[0].ChangedFields) != 0 {
		t.Fatalf("changed fields = %+v", rec.outcomes[0].ChangedFields)
	}

	owner := shipped
	owner.Actor = nil
	rec = &recorder{}
	if err := newTestModule(rec, fixedSeller{store: openStore()}).OnOrderShipped(t.Context(), owner); err != nil || len(rec.recorded) != 0 {
		t.Fatalf("owner: %v, %d rows", err, len(rec.recorded))
	}

	other := shipped
	other.StoreID = idfixture.Store(6)
	rec = &recorder{}
	if err := newTestModule(rec, fixedSeller{store: openStore()}).OnOrderShipped(t.Context(), other); err == nil || len(rec.recorded) != 0 {
		t.Fatalf("another store: %v, %d rows", err, len(rec.recorded))
	}
}

func TestOrderCancelledLeavesOneAuditRowWithTheReasonForADelegateAndNoneForTheOwner(t *testing.T) {
	actor := &delegatedactor.Actor{SessionID: testSessionID, AdminID: idfixture.Admin(1), StoreID: idfixture.Store(5), RequestID: uuid.New().String()}
	cancelled := ordering.OrderCancelled{OrderNo: "O1", StoreID: idfixture.Store(5), BuyerID: idfixture.Buyer(9), Remark: "缺貨", RefundAmount: 660, Actor: actor}
	rec := &recorder{}
	if err := newTestModule(rec, fixedSeller{store: openStore()}).OnOrderCancelled(t.Context(), cancelled); err != nil {
		t.Fatal(err)
	}
	if len(rec.recorded) != 1 || rec.recorded[0].Action != AuditOrderCancel || rec.recorded[0].Capability != CapabilityOrdersRefund ||
		rec.recorded[0].ResourceType != ResourceOrder || rec.recorded[0].ResourceID != "O1" || rec.recorded[0].ResourceName != "O1" || rec.recorded[0].RequestID != actor.RequestID {
		t.Fatalf("audit = %+v", rec.recorded)
	}
	if got := rec.outcomes[0].ChangedFields; !slices.Equal(got, []ChangedField{{Field: "cancel_reason", Label: "取消原因", After: "缺貨"}}) {
		t.Fatalf("changed fields = %+v", got)
	}

	owner := cancelled
	owner.Actor = nil
	rec = &recorder{}
	if err := newTestModule(rec, fixedSeller{store: openStore()}).OnOrderCancelled(t.Context(), owner); err != nil || len(rec.recorded) != 0 {
		t.Fatalf("owner: %v, %d rows", err, len(rec.recorded))
	}
}

func TestSellerRefundLeavesOneAuditRowWithTheReasonAndAmountForADelegateAndNoneForTheOwner(t *testing.T) {
	actor := &delegatedactor.Actor{SessionID: testSessionID, AdminID: idfixture.Admin(1), StoreID: idfixture.Store(5), RequestID: uuid.New().String()}
	refunded := ordering.SellerRefundIssued{AfterSaleFacts: ordering.AfterSaleFacts{OrderNo: "O1", StoreID: idfixture.Store(5), BuyerID: idfixture.Buyer(9), Reason: "少寄", Amount: 660}, Actor: actor}
	rec := &recorder{}
	if err := newTestModule(rec, fixedSeller{store: openStore()}).OnSellerRefundIssued(t.Context(), refunded); err != nil {
		t.Fatal(err)
	}
	if len(rec.recorded) != 1 || rec.recorded[0].Action != AuditOrderRefund || rec.recorded[0].Capability != CapabilityOrdersRefund ||
		rec.recorded[0].ResourceType != ResourceOrder || rec.recorded[0].ResourceID != "O1" || rec.recorded[0].ResourceName != "O1" || rec.recorded[0].RequestID != actor.RequestID {
		t.Fatalf("audit = %+v", rec.recorded)
	}
	want := []ChangedField{{Field: "refund_reason", Label: "退款原因", After: "少寄"}, {Field: "refund_amount", Label: "退款金額", After: "660"}}
	if got := rec.outcomes[0].ChangedFields; !slices.Equal(got, want) {
		t.Fatalf("changed fields = %+v", got)
	}

	owner := refunded
	owner.Actor = nil
	rec = &recorder{}
	if err := newTestModule(rec, fixedSeller{store: openStore()}).OnSellerRefundIssued(t.Context(), owner); err != nil || len(rec.recorded) != 0 {
		t.Fatalf("owner: %v, %d rows", err, len(rec.recorded))
	}
}

func TestStepsRefuseAZeroTicket(t *testing.T) {
	rec := &recorder{}
	m := newTestModule(rec, fixedSeller{store: openStore()})
	cause := errors.New("boom")
	for name, err := range map[string]error{
		"讀取完成": m.CompleteDelegatedRead(t.Context(), DelegatedReadTicket{}),
		"讀取失敗": m.FailDelegatedRead(t.Context(), DelegatedReadTicket{}, cause),
		"寫入完成": m.CompleteDelegatedWrite(t.Context(), DelegatedWriteTicket{}),
		"寫入失敗": m.FailDelegatedWrite(t.Context(), DelegatedWriteTicket{}, cause),
	} {
		if !errors.Is(err, errTicketNotIssued) {
			t.Errorf("%s：err = %v，預期拒絕零值憑據", name, err)
		}
	}
	if len(rec.got) != 0 || len(rec.recorded) != 0 {
		t.Errorf("零值憑據寫了稽核：FAILED %d、SUCCEEDED %d", len(rec.got), len(rec.recorded))
	}
}
