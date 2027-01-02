//go:build integration

package delegation

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var (
	methodRead      = DelegatedMethod{Capability: CapabilityPostsRead, Action: AuditPostRead, Resource: ResourcePost}
	methodCreate    = DelegatedMethod{Capability: CapabilityPostsWrite, Action: AuditPostCreate, Resource: ResourcePost}
	methodUpdate    = DelegatedMethod{Capability: CapabilityPostsWrite, Action: AuditPostUpdate, Resource: ResourcePost}
	methodPublish   = DelegatedMethod{Capability: CapabilityPostsPublish, Action: AuditPostPublish, Resource: ResourcePost}
	methodUnpublish = DelegatedMethod{Capability: CapabilityPostsPublish, Action: AuditPostUnpublish, Resource: ResourcePost}
	methodSchedule  = DelegatedMethod{Capability: CapabilityPostsPublish, Action: AuditPostSchedule, Resource: ResourcePost}

	methodCreateRelease  = DelegatedMethod{Capability: CapabilityPostsPublish, Action: AuditPostCreate, Resource: ResourcePost}
	methodCancelSchedule = DelegatedMethod{Capability: CapabilityPostsPublish, Action: AuditPostScheduleCancel, Resource: ResourcePost}
	methodDelete         = DelegatedMethod{Capability: CapabilityPostsDelete, Action: AuditPostDelete, Resource: ResourcePost}
)

type operator struct {
	storeID ids.StoreID
	admin   ids.AdminID
	session issuedSession
}

func (f *fixture) newOperator(t *testing.T, tag string, caps ...Capability) operator {
	t.Helper()
	f.storeFn = func(id ids.StoreID) (seller.Store, error) { return f.sellers.Store(context.Background(), id) }
	if len(caps) == 0 {
		caps = []Capability{CapabilityPostsRead, CapabilityPostsWrite, CapabilityPostsPublish}
	}
	storeID := f.exposableStore(t)
	admin := f.delegationAdmin(t, tag+"@hawkr.example", true)
	granted := caps
	if !slices.Contains(granted, CapabilityProductsRead) {
		granted = append([]Capability{CapabilityProductsRead}, caps...)
	}
	f.grant(t, admin, storeID, granted...)
	return operator{storeID: storeID, admin: admin, session: f.start(t, startInput(admin, storeID, "ik-"+tag, caps...))}
}

func (f *fixture) caller(t *testing.T, o operator, m DelegatedMethod) DelegatedCaller {
	t.Helper()
	s, err := f.resolve(context.Background(), o.session, true)
	if err != nil {
		t.Fatal(err)
	}
	return DelegatedCaller{Session: s, Method: m, CorrelationID: "corr-it", UserAgent: "integration-test"}
}

func (f *fixture) op(reason string) uuid.UUID {
	return uuid.New()
}

func (f *fixture) auditRows(t *testing.T, sessionID ids.DelegationSessionID, action string) int {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND action = $2`, sessionID, action)
}

func (f *fixture) succeededRowsOfRequest(t *testing.T, sessionID ids.DelegationSessionID, requestID string) int {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND request_id = $2 AND result = 'SUCCEEDED'`, sessionID, requestID)
}

func (f *fixture) resultRows(t *testing.T, sessionID ids.DelegationSessionID, result string) int {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND result = $2`, sessionID, result)
}

func (f *fixture) postCount(t *testing.T, storeID ids.StoreID) int {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM social.posts WHERE store_id = $1`, storeID)
}

type failedRow struct {
	failureReason              *string
	requestID, capability, cor string
	n                          int
}

func (f *fixture) failedRow(t *testing.T, sessionID ids.DelegationSessionID, action string) failedRow {
	t.Helper()
	var r failedRow
	r.n = f.count(t, `SELECT count(*) FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND action = $2 AND result = 'FAILED'`, sessionID, action)
	if r.n == 0 {
		return r
	}
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT failure_reason, request_id, capability, correlation_id
		FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND action = $2 AND result = 'FAILED' ORDER BY created_at DESC, id DESC LIMIT 1`, sessionID, action).
		Scan(&r.failureReason, &r.requestID, &r.capability, &r.cor); err != nil {
		t.Fatal(err)
	}
	return r
}

func wantFailureReason(t *testing.T, what string, got *string, want string) {
	t.Helper()
	if got == nil || *got != want {
		t.Fatalf("%s 的 failure_reason = %v，預期 %s", what, got, want)
	}
}

type written struct {
	Post       social.Post
	AuditLogID ids.AdminAuditLogID
	PublishAt  *time.Time
}

func (f *fixture) writePost(c DelegatedCaller, w DelegatedWrite, do func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (social.Post, *time.Time, error)) (written, error) {
	ctx := context.Background()
	var out written
	err := runDelegatedWrite(f.m, ctx, c, w, func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error {
		out.AuditLogID = actor.AuditID
		p, at, err := do(ctx, st, actor)
		if err != nil {
			return err
		}
		out.Post, out.PublishAt = p, at
		return nil
	})
	if err != nil {
		f.m.RecordDelegatedFailure(ctx, c, w, err)
		return written{}, err
	}
	return out, nil
}

func (f *fixture) operatorToken(t *testing.T, o operator) string {
	t.Helper()
	return f.stage(t, sellerfixture.Uploader{AdminID: o.admin, Store: o.storeID})
}

func (f *fixture) createPost(c DelegatedCaller, op uuid.UUID, body, token string) (written, error) {
	return f.writePost(c, DelegatedWrite{RequestID: op},
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (social.Post, *time.Time, error) {
			p, err := f.realSocial.CreatePost(ctx, st, social.CreatePostInput{Body: body, ImageToken: token}, actor)
			return p, nil, err
		})
}

func (f *fixture) mustCreate(t *testing.T, o operator, op uuid.UUID, body string) written {
	t.Helper()
	r, err := f.createPost(f.caller(t, o, methodCreate), op, body, f.operatorToken(t, o))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (f *fixture) updatePost(c DelegatedCaller, op uuid.UUID, id uuid.UUID, version int64, body string) (written, error) {
	return f.writePost(c, DelegatedWrite{RequestID: op, ResourceID: id.String(), Version: &version},
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (social.Post, *time.Time, error) {
			p, err := f.realSocial.UpdatePost(ctx, st, social.UpdatePostInput{PostID: id, Version: version, Body: &body}, actor)
			return p, nil, err
		})
}

func (f *fixture) transition(c DelegatedCaller, op uuid.UUID, id uuid.UUID, version int64) (written, error) {
	action := c.Method.Action
	return f.writePost(c, DelegatedWrite{RequestID: op, ResourceID: id.String(), Version: &version},
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (social.Post, *time.Time, error) {
			var p social.Post
			var err error
			if action == AuditPostPublish {
				p, err = f.realSocial.PublishPost(ctx, st, id, version, actor)
			} else {
				p, err = f.realSocial.UnpublishPost(ctx, st, id, version, actor)
			}
			return p, nil, err
		})
}

func (f *fixture) schedulePost(c DelegatedCaller, op uuid.UUID, id uuid.UUID, version int64, at time.Time) (written, error) {
	by := social.ScheduledBy{Kind: social.ScheduleByDelegation, Ref: fmt.Sprint(c.Session.ID)}
	return f.writePost(c, DelegatedWrite{RequestID: op, ResourceID: id.String(), Version: &version},
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (social.Post, *time.Time, error) {
			s, err := f.realSocial.SchedulePost(ctx, st, social.SchedulePostInput{PostID: id, Version: version, PublishAt: at, By: by}, actor)
			sat := s.Schedule.PublishAt
			return s.Post, &sat, err
		})
}

func (f *fixture) readPost(c DelegatedCaller, id uuid.UUID) (social.Post, error) {
	var p social.Post
	err := runDelegatedRead(f.m, context.Background(), c, id.String(), func(ctx context.Context, st seller.Store) error {
		var err error
		p, err = f.realSocial.MyPost(ctx, st, id)
		return err
	})
	return p, err
}

func TestEveryDelegatedPostWriteLeavesOneSucceededAuditRow(t *testing.T) {
	f := build(t, true)
	ctx := context.Background()
	o := f.newOperator(t, "writer")
	sid := o.session.Session.ID

	createOp := f.op("店家請我們代為建立")
	created := f.mustCreate(t, o, createOp, "代行建立的貼文")
	if created.Post.Status != social.StatusDraft {
		t.Fatalf("created = %+v", created)
	}
	updOp := f.op("修改錯字")
	updated, err := f.updatePost(f.caller(t, o, methodUpdate), updOp, created.Post.ID, created.Post.Version, "改過的貼文")
	if err != nil {
		t.Fatal(err)
	}
	pubOp := f.op("店家要求上架")
	published, err := f.transition(f.caller(t, o, methodPublish), pubOp, created.Post.ID, updated.Post.Version)
	if err != nil {
		t.Fatal(err)
	}
	if published.Post.Status != social.StatusPublished {
		t.Fatalf("published = %+v", published.Post)
	}
	unOp := f.op("內容有爭議先下架")
	unpublished, err := f.transition(f.caller(t, o, methodUnpublish), unOp, created.Post.ID, published.Post.Version)
	if err != nil {
		t.Fatal(err)
	}
	schedOp := f.op("改排在週末")
	at := f.now.Add(2 * time.Hour)
	scheduled, err := f.schedulePost(f.caller(t, o, methodSchedule), schedOp, created.Post.ID, unpublished.Post.Version, at)
	if err != nil {
		t.Fatal(err)
	}
	if scheduled.PublishAt == nil || !scheduled.PublishAt.Equal(at) {
		t.Fatalf("排定時間 = %v", scheduled.PublishAt)
	}

	want := []struct {
		action, capability, reason string
		op                         uuid.UUID
		result                     written
	}{
		{"POST_CREATE", "POSTS_WRITE", "店家請我們代為建立", createOp, created},
		{"POST_UPDATE", "POSTS_WRITE", "修改錯字", updOp, updated},
		{"POST_PUBLISH", "POSTS_PUBLISH", "店家要求上架", pubOp, published},
		{"POST_UNPUBLISH", "POSTS_PUBLISH", "內容有爭議先下架", unOp, unpublished},
		{"POST_SCHEDULE", "POSTS_PUBLISH", "改排在週末", schedOp, scheduled},
	}
	for _, w := range want {
		if n := f.auditRows(t, sid, w.action); n != 1 {
			t.Fatalf("%s 的稽核要恰好一列：%d", w.action, n)
		}
		var (
			result, origin, capability, resourceType, resourceID, requestID string
			after                                                           *int64
			id                                                              ids.AdminAuditLogID
		)
		if err := f.db.Pool().QueryRow(ctx, `SELECT id, result, origin, capability, resource_type, resource_id, request_id,
			resource_version_after FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND action = $2`, sid, w.action).
			Scan(&id, &result, &origin, &capability, &resourceType, &resourceID, &requestID, &after); err != nil {
			t.Fatal(err)
		}
		if result != "SUCCEEDED" || origin != "INTERACTIVE" || capability != w.capability || resourceType != "POST" || resourceID != created.Post.ID.String() ||
			id != w.result.AuditLogID || after == nil || *after != w.result.Post.Version {
			t.Fatalf("%s 的稽核列 = %s %s %s %s %s id=%s after=%v", w.action, result, origin, capability, resourceType, resourceID, id, after)
		}
		if requestID != w.op.String() {
			t.Fatalf("%s 的 request_id %q，預期是 %s", w.action, requestID, w.op)
		}
	}
	if n := f.resultRows(t, sid, "FAILED"); n != 0 {
		t.Fatalf("成功的寫入留下 %d 列 FAILED", n)
	}
	var kind, ref string
	if err := f.db.Pool().QueryRow(ctx, `SELECT scheduled_by_kind, scheduled_by_ref FROM social.post_schedules WHERE post_id = $1 AND state = 'PENDING'`, scheduled.Post.ID).Scan(&kind, &ref); err != nil {
		t.Fatal(err)
	}
	if kind != "DELEGATION" || ref != fmt.Sprint(sid) {
		t.Fatalf("排程的發起者 = %s %s", kind, ref)
	}
}

func TestSocialFailureLeavesNoSucceededRowButAFailedRow(t *testing.T) {
	f := build(t, true)
	o := f.newOperator(t, "rollback")
	sid := o.session.Session.ID
	p := f.draftPost(t, o.storeID)
	c := f.caller(t, o, methodPublish)

	op := f.op("版本過期的發布")
	stale := p.Version + 100
	_, err := f.transition(c, op, p.ID, stale)
	if err == nil {
		t.Fatal("過期的版本要失敗")
	}
	if n := f.resultRows(t, sid, "SUCCEEDED"); n != 0 {
		t.Fatalf("social 失敗後 SUCCEEDED %d 列，預期 0", n)
	}
	row := f.failedRow(t, sid, "POST_PUBLISH")
	if row.n != 1 || row.failureReason == nil || *row.failureReason != "VERSION_CONFLICT" || row.requestID != op.String() || row.capability != "POSTS_PUBLISH" {
		t.Fatalf("FAILED 列 = %+v", row)
	}
	if got := f.postStatus(t, p.ID); got != "DRAFT" {
		t.Fatalf("貼文 = %s", got)
	}
	if _, err := f.transition(c, op, p.ID, p.Version); err != nil {
		t.Fatal(err)
	}
	if n := f.succeededRowsOfRequest(t, sid, op.String()); n != 1 {
		t.Fatalf("成功後這個 request_id 的 SUCCEEDED 列 %d，預期 1", n)
	}
	if f.resultRows(t, sid, "SUCCEEDED") != 1 || f.resultRows(t, sid, "FAILED") != 1 {
		t.Fatalf("SUCCEEDED %d、FAILED %d，預期各 1", f.resultRows(t, sid, "SUCCEEDED"), f.resultRows(t, sid, "FAILED"))
	}
}

func TestDelegatedPostUsesOnlyTheImageItsOwnSessionUploaded(t *testing.T) {
	f := build(t, true)
	o := f.newOperator(t, "post-image")
	p := f.mustCreate(t, o, f.op("建立"), "有圖的貼文").Post
	replace := func(token string) (written, error) {
		return f.writePost(f.caller(t, o, methodUpdate), DelegatedWrite{RequestID: f.op("換圖"), ResourceID: p.ID.String(), Version: &p.Version},
			func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (social.Post, *time.Time, error) {
				out, err := f.realSocial.UpdatePost(ctx, st, social.UpdatePostInput{PostID: p.ID, Version: p.Version, ImageToken: token}, actor)
				return out, nil, err
			})
	}
	if _, err := replace(f.postToken(t, o.storeID)); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("店主上傳的圖不能由代行人員使用：%v", err)
	}
	if _, err := replace(f.operatorToken(t, o)); err != nil {
		t.Fatalf("代行人員要能用自己上傳的圖：%v", err)
	}
}

func TestEndedOrRevokedSessionCannotWriteAndLeavesFailedRows(t *testing.T) {
	f := build(t, true)
	ctx := context.Background()
	o := f.newOperator(t, "ended")
	sid := o.session.Session.ID
	live := f.caller(t, o, methodCreate)

	if _, err := f.m.RevokeDelegation(ctx, RevokeDelegationInput{SessionID: sid, AdminID: o.admin, Reason: "測試撤銷"}); err != nil {
		t.Fatal(err)
	}
	_, err := f.createPost(live, f.op("撤銷之後"), "x", f.operatorToken(t, o))
	if d, ok := DelegationDenialOf(err); !ok || d.Denial != DenialSessionRevoked {
		t.Fatalf("撤銷後（舊快照）：%v，預期 DenialSessionRevoked", err)
	}
	fresh := f.caller(t, o, methodCreate)
	if fresh.Session.Status != DelegationRevoked {
		t.Fatalf("status = %s", fresh.Session.Status)
	}
	if _, err := f.createPost(fresh, f.op("again"), "x", "tok-y"); err == nil {
		t.Fatal("REVOKED 的 session 不能寫")
	}
	if n := f.postCount(t, o.storeID); n != 0 {
		t.Fatalf("貼文 %d 篇，預期 0", n)
	}
	if n := f.resultRows(t, sid, "SUCCEEDED"); n != 0 {
		t.Fatalf("SUCCEEDED %d 列，預期 0", n)
	}
	row := f.failedRow(t, sid, "POST_CREATE")
	if row.n != 2 {
		t.Fatalf("FAILED %d 列，預期 2", row.n)
	}
	wantFailureReason(t, "撤銷的 session", row.failureReason, "SESSION_REVOKED")

	o2 := f.newOperator(t, "ended2")
	if err := f.end(ctx, o2.session); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(time.Second)
	exp := f.caller(t, o2, methodCreate)
	if exp.Session.Status != DelegationExpired {
		t.Fatalf("status = %s", exp.Session.Status)
	}
	if _, err := f.createPost(exp, f.op("結束後"), "x", "tok-z"); err == nil {
		t.Fatal("已結束的 session 不能寫")
	}
	if n := f.postCount(t, o2.storeID); n != 0 {
		t.Fatalf("貼文 %d 篇，預期 0", n)
	}
	row = f.failedRow(t, o2.session.Session.ID, "POST_CREATE")
	if row.n != 1 {
		t.Fatalf("FAILED %d 列，預期 1", row.n)
	}
	wantFailureReason(t, "結束的 session", row.failureReason, "SESSION_EXPIRED")
}

func TestMissingCapabilityIsRejectedAndLeavesFailedRows(t *testing.T) {
	f := build(t, true)
	o := f.newOperator(t, "readonly", CapabilityPostsRead)
	sid := o.session.Session.ID
	p := f.draftPost(t, o.storeID)
	deny := func(name string, err error) {
		t.Helper()
		if d, ok := DelegationDenialOf(err); !ok || d.Denial != DenialCapabilityDenied {
			t.Errorf("%s：%v，預期 DenialCapabilityDenied", name, err)
		}
	}
	_, err := f.createPost(f.caller(t, o, methodCreate), f.op("r"), "x", "tok-1")
	deny("建立", err)
	_, err = f.updatePost(f.caller(t, o, methodUpdate), f.op("r"), p.ID, p.Version, "x")
	deny("修改", err)
	_, err = f.transition(f.caller(t, o, methodPublish), f.op("r"), p.ID, p.Version)
	deny("發布", err)
	_, err = f.transition(f.caller(t, o, methodUnpublish), f.op("r"), p.ID, p.Version)
	deny("下架", err)
	_, err = f.schedulePost(f.caller(t, o, methodSchedule), f.op("r"), p.ID, p.Version, f.now.Add(time.Hour))
	deny("排程", err)
	if n := f.resultRows(t, sid, "SUCCEEDED"); n != 0 {
		t.Fatalf("被擋下的寫入留下 %d 列 SUCCEEDED", n)
	}
	for _, a := range []string{"POST_CREATE", "POST_UPDATE", "POST_PUBLISH", "POST_UNPUBLISH", "POST_SCHEDULE"} {
		row := f.failedRow(t, sid, a)
		if row.n != 1 {
			t.Fatalf("%s 的 FAILED %d 列，預期 1", a, row.n)
		}
		wantFailureReason(t, a, row.failureReason, "CAPABILITY_DENIED")
	}
	if n := f.postCount(t, o.storeID); n != 1 {
		t.Fatalf("貼文 %d 篇，預期只有一開始的草稿", n)
	}
	if _, err := f.readPost(f.caller(t, o, methodRead), p.ID); err != nil {
		t.Fatal(err)
	}
	if n := f.auditRows(t, sid, "POST_READ"); n != 1 || f.resultRows(t, sid, "SUCCEEDED") < 1 {
		t.Fatalf("成功的讀取要留下恰好 1 列 POST_READ 稽核：%d", n)
	}
	w := f.newOperator(t, "noposts", CapabilityProductsRead)
	_, err = f.readPost(f.caller(t, w, methodRead), p.ID)
	deny("讀取", err)
	row := f.failedRow(t, w.session.Session.ID, "POST_READ")
	if row.n != 1 {
		t.Fatalf("被拒絕的讀取 FAILED %d 列，預期 1", row.n)
	}
	wantFailureReason(t, "被拒絕的讀取", row.failureReason, "CAPABILITY_DENIED")
}

func TestStoreNotDelegableAtRequestTimeRejectsWithoutRevoking(t *testing.T) {
	f := build(t, true)
	ctx := context.Background()
	o := f.newOperator(t, "closedstore")
	sid := o.session.Session.ID
	p := f.draftPost(t, o.storeID)
	f.storeFn = fixedFn(seller.Closed, false)

	_, err := f.createPost(f.caller(t, o, methodCreate), f.op("店家關了"), "x", "tok-closed")
	if d, ok := DelegationDenialOf(err); !ok || d.Denial != DenialStoreClosed {
		t.Fatalf("寫入：%v，預期 DenialStoreClosed", err)
	}
	_, err = f.readPost(f.caller(t, o, methodRead), p.ID)
	if d, ok := DelegationDenialOf(err); !ok || d.Denial != DenialStoreClosed {
		t.Fatalf("讀取：%v，預期 DenialStoreClosed", err)
	}
	for _, a := range []string{"POST_CREATE", "POST_READ"} {
		row := f.failedRow(t, sid, a)
		if row.n != 1 {
			t.Fatalf("%s 的 FAILED %d 列，預期 1", a, row.n)
		}
		wantFailureReason(t, a, row.failureReason, "STORE_CLOSED")
	}
	if n := f.resultRows(t, sid, "SUCCEEDED"); n != 0 {
		t.Fatalf("SUCCEEDED %d 列，預期 0", n)
	}
	s, err := f.resolve(ctx, o.session, false)
	if err != nil || s.Status != DelegationActive || s.RevokedAt != nil {
		t.Fatalf("請求時發現店家不可代行只拒絕，不撤銷：%+v %v", s, err)
	}
}

func TestDelegatedReadsStayInTheTargetStore(t *testing.T) {
	f := build(t, true)
	o := f.newOperator(t, "scope")
	sid := o.session.Session.ID
	other := f.draftPost(t, f.exposableStore(t))
	if _, err := f.readPost(f.caller(t, o, methodRead), other.ID); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("別家的貼文：%v，預期 not_found", err)
	}
	if n := f.count(t, `SELECT count(*) FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND action = 'POST_READ' AND result = 'FAILED' AND resource_id = $2`, sid, other.ID.String()); n != 1 || f.auditRows(t, sid, "POST_READ") != 1 {
		t.Fatalf("讀別家的貼文要恰好一列帶貼文 ID 的 FAILED：%d", n)
	}
}

func TestScheduleWritesPostScheduleAuditAndThePublishInheritsItsReason(t *testing.T) {
	f := build(t, true)
	ctx := context.Background()
	o := f.newOperator(t, "sched")
	p := f.draftPost(t, o.storeID)
	op := f.op("先排好")
	at := f.now.Add(time.Hour)
	s, err := f.schedulePost(f.caller(t, o, methodSchedule), op, p.ID, p.Version, at)
	if err != nil {
		t.Fatal(err)
	}
	if n := f.auditRows(t, o.session.Session.ID, string(model.AuditPostSchedule)); n != 1 {
		t.Fatalf("POST_SCHEDULE 稽核 %d 列", n)
	}
	sched := social.Schedule{PublishAt: at}
	var kind, ref string
	if err := f.db.Pool().QueryRow(ctx, `SELECT id, scheduled_by_kind, scheduled_by_ref FROM social.post_schedules WHERE post_id = $1 AND state = 'PENDING'`, p.ID).Scan(&sched.ID, &kind, &ref); err != nil {
		t.Fatal(err)
	}
	if kind != string(social.ScheduleByDelegation) || ref != fmt.Sprint(o.session.Session.ID) || s.Post.PendingSchedule == nil {
		t.Fatalf("排程 = %s %s %+v", kind, ref, s.Post.PendingSchedule)
	}
	f.publishDue(t, sched)
	var auditID ids.AdminAuditLogID
	if err := f.db.Pool().QueryRow(ctx, `SELECT id FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND request_id = $2`,
		o.session.Session.ID, "schedule:"+sched.ID.String()).Scan(&auditID); err != nil {
		t.Fatal(err)
	}
	log := f.auditRow(t, auditID)
	if log.ReasonCode != string(o.session.Session.Reason) ||
		log.CaseReference != o.session.Session.CaseReference {
		t.Fatalf("到點發布的稽核理由未來自 session：%+v", log)
	}
}

func TestStoreSuspendedAndClosedEndThatStoresSessions(t *testing.T) {
	for name, event := range map[string]func(storeID ids.StoreID) any{
		"StoreSuspended": func(id ids.StoreID) any {
			return seller.StoreSuspended{StoreID: id, AccountID: idfixture.Account(idfixture.Number(idfixture.OffsetStore(id, int64(100)).UUID())), SuspensionID: uuid.NewV7()}
		},
		"StoreClosed": func(id ids.StoreID) any {
			return seller.StoreClosed{StoreID: id, StoreCode: idfixture.Number(id.UUID()) + 200, AccountID: idfixture.Account(idfixture.Number(idfixture.OffsetStore(id, int64(100)).UUID()))}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			ctx := context.Background()
			admin := f.delegationAdmin(t, "ops@hawkr.example", true)
			other := f.delegationAdmin(t, "other@hawkr.example", true)
			f.grant(t, admin, testStore)
			f.grant(t, other, idfixture.OffsetStore(testStore, 1))
			mine := f.start(t, startInput(admin, testStore, "ik-1"))
			theirs := f.start(t, startInput(other, idfixture.OffsetStore(testStore, 1), "ik-2"))

			f.now = f.now.Add(time.Minute)
			if err := f.db.InTx(ctx, func(ctx context.Context) error {
				switch e := event(testStore).(type) {
				case seller.StoreSuspended:
					return events.Publish(ctx, f.bus, e)
				case seller.StoreClosed:
					return events.Publish(ctx, f.bus, e)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			got, err := f.resolve(ctx, mine, true)
			if err != nil || got.Status != DelegationExpired {
				t.Fatalf("該店的 session 被結束（到期，不是進行中）：%+v %v", got, err)
			}
			s, err := f.m.DelegationSessionSummary(ctx, mine.Session.ID)
			if err != nil || s.Session.EndedAt == nil || s.Session.RevokedAt != nil || s.Session.RevokeReason != nil {
				t.Fatalf("是結束（有 ended_at），不是撤銷：%+v %v", s.Session, err)
			}
			if !s.Session.ExpiresAt.Equal(mine.Session.ExpiresAt) {
				t.Fatalf("結束不改到期時間：%v，原值 %v", s.Session.ExpiresAt, mine.Session.ExpiresAt)
			}
			if o, _ := f.resolve(ctx, theirs, false); o.Status != DelegationActive {
				t.Fatalf("別家店的 session 不受影響：%+v", o)
			}
			again := f.start(t, startInput(admin, testStore, "ik-3"))
			boom := fmt.Errorf("boom")
			if err := f.db.InTx(ctx, func(ctx context.Context) error {
				if err := f.m.OnStoreSuspended(ctx, seller.StoreSuspended{StoreID: testStore}); err != nil {
					return err
				}
				return boom
			}); !errors.Is(err, boom) {
				t.Fatalf("err = %v", err)
			}
			if o, _ := f.resolve(ctx, again, false); o.Status != DelegationActive {
				t.Fatalf("transaction 回滾，session 仍進行中：%+v", o)
			}
		})
	}
}

func TestReasonlessFailureRecordsInternal(t *testing.T) {
	f := build(t, true)
	o := f.newOperator(t, "reasonless")
	sid := o.session.Session.ID
	c := f.caller(t, o, methodCreate)
	op := f.op("內部錯誤")
	_, err := f.writePost(c, DelegatedWrite{RequestID: op},
		func(context.Context, seller.Store, *delegatedactor.Actor) (social.Post, *time.Time, error) {
			return social.Post{}, nil, errors.New("boom")
		})
	if err == nil {
		t.Fatal("要失敗")
	}
	row := f.failedRow(t, sid, "POST_CREATE")
	if row.n != 1 {
		t.Fatalf("FAILED %d 列，預期 1", row.n)
	}
	wantFailureReason(t, "沒有原因的錯誤", row.failureReason, FailureReasonInternal)
}

func TestFailureReasonCheckRejectsUnknownCodes(t *testing.T) {
	f := build(t, true)
	o := f.newOperator(t, "check")
	insert := func(result string, reason any) error {
		_, err := f.db.Pool().Exec(context.Background(), `INSERT INTO delegation.admin_operation_audit_logs
			(id, session_id, actor_admin_id, actor_display_name, target_store_id, target_seller_account_id, target_store_name,
			 origin, capability, action, resource_type, result, request_id, correlation_id, risk_level,
			 created_at, failure_reason)
			VALUES ($1, $2, '00000000-0000-7000-8000-000000000001', 'x', $3, '00000000-0000-7000-800a-000000001092', 'x', 'INTERACTIVE', 'POSTS_WRITE', 'POST_CREATE', 'POST', $4, 'r', 'c', 'LOW',
			        $5, $6)`,
			uuid.NewV7(), o.session.Session.ID, o.storeID, result, f.now, reason)
		return err
	}
	for name, tc := range map[string]struct {
		result string
		reason any
	}{
		"failed without reason": {"FAILED", nil},
		"lowercase":             {"FAILED", "version_conflict"},
		"free text":             {"FAILED", "bad code"},
		"unspecified":           {"FAILED", "UNSPECIFIED"},
		"succeeded with reason": {"SUCCEEDED", "INTERNAL"},
	} {
		if err := insert(tc.result, tc.reason); err == nil || !strings.Contains(err.Error(), "admin_operation_audit_logs_failure_reason_check") {
			t.Errorf("%s：%v", name, err)
		}
	}
	if err := insert("FAILED", "VERSION_CONFLICT"); err != nil {
		t.Errorf("合法的代碼被拒絕：%v", err)
	}
}

func TestAuditLogRejectsRemovedCodesAndUnknownSessions(t *testing.T) {
	f := build(t, true)
	o := f.newOperator(t, "audit-codes")
	insert := func(sessionID ids.DelegationSessionID, capability, action string) error {
		_, err := f.db.Pool().Exec(context.Background(), `INSERT INTO delegation.admin_operation_audit_logs
			(id, session_id, actor_admin_id, actor_display_name, target_store_id, target_seller_account_id, target_store_name,
			 origin, capability, action, resource_type, result, request_id, correlation_id, risk_level, created_at)
			VALUES ($1, $2, '00000000-0000-7000-8000-000000000001', 'x', $3, '00000000-0000-7000-800a-000000001092', 'x', 'INTERACTIVE', $4, $5, 'POST', 'SUCCEEDED', 'r', 'c', 'LOW', $6)`,
			uuid.NewV7(), sessionID, o.storeID, capability, action, f.now)
		return err
	}
	session := o.session.Session.ID
	for name, tc := range map[string]struct {
		err        error
		constraint string
	}{
		"a lowercase capability": {insert(session, "products.delete", "POST_CREATE"), "admin_operation_audit_logs_capability_check"},
		"a removed action":       {insert(session, "POSTS_WRITE", "STOREFRONT_LOGO_UPDATE"), "admin_operation_audit_logs_action_check"},
		"an unknown session":     {insert(ids.New[ids.DelegationSessionID](uuid.NewV7), "POSTS_WRITE", "POST_CREATE"), "admin_operation_audit_logs_session_id_fkey"},
	} {
		if tc.err == nil || !strings.Contains(tc.err.Error(), tc.constraint) {
			t.Errorf("%s：%v", name, tc.err)
		}
	}
	if err := insert(session, "POSTS_WRITE", "POST_CREATE"); err != nil {
		t.Errorf("合法的列被拒絕：%v", err)
	}
}

func TestOwnerPostWritesLeaveNoAuditRows(t *testing.T) {
	f := build(t, true)
	ctx := context.Background()
	o := f.newOperator(t, "owner-writes")
	st, err := f.sellers.Store(ctx, o.session.Session.Target.StoreID)
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.realSocial.CreatePost(ctx, st, social.CreatePostInput{Body: "店主的貼文", ImageToken: f.postToken(t, o.session.Session.Target.StoreID)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p, err = f.realSocial.UpdatePost(ctx, st, social.UpdatePostInput{PostID: p.ID, Version: p.Version, Body: new("店主改過")}, nil); err != nil {
		t.Fatal(err)
	}
	if p, err = f.realSocial.PublishPost(ctx, st, p.ID, p.Version, nil); err != nil {
		t.Fatal(err)
	}
	if _, err = f.realSocial.PublishPost(ctx, st, p.ID, p.Version, nil); err != nil {
		t.Fatal(err)
	}
	if p, err = f.realSocial.UnpublishPost(ctx, st, p.ID, p.Version, nil); err != nil {
		t.Fatal(err)
	}
	if _, err = f.realSocial.UnpublishPost(ctx, st, p.ID, p.Version, nil); err != nil {
		t.Fatal(err)
	}
	if _, err = f.realSocial.SchedulePost(ctx, st, social.SchedulePostInput{
		PostID: p.ID, Version: p.Version, PublishAt: f.now.Add(2 * time.Hour), By: social.ScheduledBy{Kind: social.ScheduleByOwner},
	}, nil); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM delegation.admin_operation_audit_logs WHERE resource_id = $1`, p.ID.String()); n != 0 {
		t.Fatalf("店主的寫入留下 %d 列稽核，預期 0", n)
	}
}

func TestMediaUploadDenialLeavesAFailedRowAndSuccessLeavesNone(t *testing.T) {
	f := build(t, true)
	methodUpload := DelegatedMethod{Capability: CapabilityMediaUpload, Action: AuditMediaUpload, Resource: ResourceMedia}
	read := func(c DelegatedCaller) error {
		return runDelegatedRead(f.m, context.Background(), c, "", func(context.Context, seller.Store) error { return nil })
	}
	no := f.newOperator(t, "noupload", CapabilityPostsRead)
	if d, ok := DelegationDenialOf(read(f.caller(t, no, methodUpload))); !ok || d.Denial != DenialCapabilityDenied {
		t.Fatalf("缺 media.upload：%v，預期 DenialCapabilityDenied", d)
	}
	row := f.failedRow(t, no.session.Session.ID, "MEDIA_UPLOAD")
	if row.n != 1 || row.capability != "MEDIA_UPLOAD" {
		t.Fatalf("FAILED 列 = %+v", row)
	}
	wantFailureReason(t, "缺 media.upload", row.failureReason, "CAPABILITY_DENIED")
	if n := f.count(t, `SELECT count(*) FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND action = 'MEDIA_UPLOAD' AND resource_type = 'MEDIA'`, no.session.Session.ID); n != 1 {
		t.Fatalf("MEDIA 資源的稽核列 %d 列，預期 1", n)
	}

	yes := f.newOperator(t, "upload", CapabilityMediaUpload)
	if err := read(f.caller(t, yes, methodUpload)); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM delegation.admin_operation_audit_logs WHERE session_id = $1`, yes.session.Session.ID); n != 0 {
		t.Fatalf("成功的上傳留下 %d 列稽核，預期 0", n)
	}
}

func TestSucceededDelegatedReadLeavesOneAuditRowAndCountsInTheSummary(t *testing.T) {
	f := build(t, true)
	ctx := context.Background()
	o := f.newOperator(t, "reader")
	sid := o.session.Session.ID
	c := f.caller(t, o, methodRead)
	c.CorrelationID = "corr-read-1"
	if err := runDelegatedRead(f.m, ctx, c, "post-9", func(context.Context, seller.Store) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if got := f.auditRows(t, sid, string(AuditPostRead)); got != 1 || f.succeededRowsOfRequest(t, sid, "corr-read-1") != 1 || f.count(t, `SELECT count(*) FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND request_id = $2 AND resource_id = $3`, sid, "corr-read-1", "post-9") != 1 {
		t.Fatalf("一次成功的讀取要恰好一列 SUCCEEDED 稽核：%d", got)
	}
	failing := errors.New("not found")
	if err := runDelegatedRead(f.m, ctx, c, "", func(context.Context, seller.Store) error { return failing }); !errors.Is(err, failing) {
		t.Fatal(err)
	}
	if ok, failed := f.resultRows(t, sid, "SUCCEEDED"), f.resultRows(t, sid, "FAILED"); ok != 1 || failed != 1 {
		t.Fatalf("讀取失敗只寫 FAILED、不寫成功列：SUCCEEDED %d、FAILED %d", ok, failed)
	}
	page, err := f.m.StoreDelegationActions(ctx, o.session.Session.Target.StoreID, sid, DelegationPaging[ids.AdminAuditLogID]{PageSize: 10})
	if err != nil || len(page.Actions) != 2 || page.Actions[0].Action != AuditPostRead || page.Actions[1].Action != AuditPostRead {
		t.Fatalf("賣家的活動頁要看到成功與失敗的讀取：%+v %v", page, err)
	}
	seen := f.collectEnded()
	if err := f.end(ctx, o.session); err != nil {
		t.Fatal(err)
	}
	if len(*seen) != 1 || (*seen)[0].ReadCount != 1 || (*seen)[0].ChangeCount != 0 {
		t.Fatalf("結束摘要要算到 1 次讀取：%+v", *seen)
	}
}

func TestDelegatedCreateWithPublishLeavesACreateRowAndAPublishRowForTheDelegate(t *testing.T) {
	f := build(t, true)
	ctx := context.Background()
	o := f.newOperator(t, "create-publish", CapabilityPostsRead, CapabilityPostsWrite, CapabilityPostsPublish)
	sid := o.session.Session.ID
	op := f.op("店家請我們代為建立並上架")
	method := DelegatedMethod{Capability: CapabilityPostsPublish, Action: AuditPostCreate, Resource: ResourcePost}
	token := f.operatorToken(t, o)
	r, err := f.writePost(f.caller(t, o, method), DelegatedWrite{RequestID: op},
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (social.Post, *time.Time, error) {
			p, err := f.realSocial.CreatePost(ctx, st, social.CreatePostInput{Body: "建立並發布", ImageToken: token, Publish: true}, actor)
			return p, nil, err
		})
	if err != nil {
		t.Fatal(err)
	}
	if r.Post.Status != social.StatusPublished {
		t.Fatalf("post = %+v", r.Post)
	}
	if n := f.succeededRowsOfRequest(t, sid, op.String()); n != 2 {
		t.Fatalf("SUCCEEDED 稽核列 %d 列，預期 POST_CREATE 與 POST_PUBLISH 兩列", n)
	}
	for action, capability := range map[string]string{string(AuditPostCreate): string(CapabilityPostsWrite), string(AuditPostPublish): string(CapabilityPostsPublish)} {
		var n int
		if err := f.db.Pool().QueryRow(ctx, `SELECT count(*) FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND request_id = $2 AND result = 'SUCCEEDED' AND action = $3 AND capability = $4 AND actor_admin_id = $5 AND resource_id = $6`,
			sid, op.String(), action, capability, o.admin, r.Post.ID.String()).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("%s（%s）歸屬代行者的列 %d 列，預期 1", action, capability, n)
		}
	}
	var id string
	if err := f.db.Pool().QueryRow(ctx, `SELECT id::text FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND request_id = $2 AND action = $3`, sid, op.String(), string(AuditPostCreate)).Scan(&id); err != nil || id != r.AuditLogID.String() {
		t.Fatalf("回給呼叫者的稽核 ID = %s，建立列 = %s（%v）", r.AuditLogID, id, err)
	}
}

func (f *fixture) createScheduledPost(c DelegatedCaller, op uuid.UUID, body, token string, at time.Time) (written, error) {
	by := social.ScheduledBy{Kind: social.ScheduleByDelegation, Ref: fmt.Sprint(c.Session.ID)}
	return f.writePost(c, DelegatedWrite{RequestID: op},
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (social.Post, *time.Time, error) {
			p, err := f.realSocial.CreatePost(ctx, st, social.CreatePostInput{Body: body, ImageToken: token, Schedule: &social.ScheduleRequest{PublishAt: at, By: by}}, actor)
			return p, nil, err
		})
}

func (f *fixture) cancelPostSchedule(c DelegatedCaller, op, id uuid.UUID, version int64) (written, error) {
	return f.writePost(c, DelegatedWrite{RequestID: op, ResourceID: id.String(), Version: &version},
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (social.Post, *time.Time, error) {
			next, err := f.realSocial.CancelPostSchedule(ctx, st, id, version, actor)
			return social.Post{ID: id, Version: next}, nil, err
		})
}

func (f *fixture) deletePost(c DelegatedCaller, op, id uuid.UUID, version int64) (written, error) {
	return f.writePost(c, DelegatedWrite{RequestID: op, ResourceID: id.String(), Version: &version},
		func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (social.Post, *time.Time, error) {
			return social.Post{ID: id}, nil, f.realSocial.DeleteOwnPost(ctx, st, id, version, actor)
		})
}

func (f *fixture) pendingSchedules(t *testing.T, postID uuid.UUID) int {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM social.post_schedules WHERE post_id = $1 AND state = 'PENDING'`, postID)
}

func (f *fixture) cancelReason(t *testing.T, scheduleID uuid.UUID) string {
	t.Helper()
	var reason string
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT cancel_reason FROM social.post_schedules WHERE id = $1 AND state = 'CANCELED'`, scheduleID).Scan(&reason); err != nil {
		t.Fatal(err)
	}
	return reason
}

func TestDelegatedCreateWithAScheduleLeavesBothAuditRowsOrNothing(t *testing.T) {
	f := build(t, true)
	o := f.newOperator(t, "create-scheduled")
	sid := o.session.Session.ID

	bad := f.op("太近")
	if _, err := f.createScheduledPost(f.caller(t, o, methodCreateRelease), bad, "排太近", f.operatorToken(t, o), f.now.Add(time.Minute)); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("時間超出界限：%v", err)
	}
	if n := f.postCount(t, o.storeID); n != 0 || f.resultRows(t, sid, "SUCCEEDED") != 0 {
		t.Fatalf("排程被拒後不能留下貼文或成功稽核：貼文 %d", n)
	}
	if row := f.failedRow(t, sid, "POST_CREATE"); row.n != 1 {
		t.Fatalf("POST_CREATE 的 FAILED %d 列", row.n)
	}

	op := f.op("排好")
	r, err := f.createScheduledPost(f.caller(t, o, methodCreateRelease), op, "排程建立", f.operatorToken(t, o), f.now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if r.Post.Status != social.StatusDraft || r.Post.PendingSchedule == nil || r.Post.PendingSchedule.By != social.ScheduleByDelegation || f.pendingSchedules(t, r.Post.ID) != 1 {
		t.Fatalf("post = %+v", r.Post)
	}
	if n := f.succeededRowsOfRequest(t, sid, op.String()); n != 2 {
		t.Fatalf("SUCCEEDED 稽核列 %d 列，預期 POST_CREATE 與 POST_SCHEDULE", n)
	}
	for _, a := range []AuditAction{AuditPostCreate, AuditPostSchedule} {
		if n := f.count(t, `SELECT count(*) FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND request_id = $2 AND action = $3 AND resource_id = $4 AND result = 'SUCCEEDED'`,
			sid, op.String(), string(a), r.Post.ID.String()); n != 1 {
			t.Fatalf("%s %d 列", a, n)
		}
	}

	noPublish := f.newOperator(t, "create-scheduled-nopublish", CapabilityPostsRead, CapabilityPostsWrite)
	_, err = f.createScheduledPost(f.caller(t, noPublish, methodCreateRelease), f.op("r"), "x", "tok-x", f.now.Add(time.Hour))
	if d, ok := DelegationDenialOf(err); !ok || d.Denial != DenialCapabilityDenied || f.postCount(t, noPublish.storeID) != 0 {
		t.Fatalf("沒有 posts.publish 不能建立即排程：%v", err)
	}
}

func TestDelegateCancelsAnOwnersScheduleWithOneAuditRow(t *testing.T) {
	f := build(t, true)
	ctx := context.Background()
	o := f.newOperator(t, "cancel-schedule")
	sid := o.session.Session.ID
	p := f.draftPost(t, o.storeID)
	st, err := f.sellers.Store(ctx, o.storeID)
	if err != nil {
		t.Fatal(err)
	}
	s, err := f.realSocial.SchedulePost(ctx, st, social.SchedulePostInput{PostID: p.ID, Version: p.Version, PublishAt: f.now.Add(time.Hour), By: social.ScheduledBy{Kind: social.ScheduleByOwner}}, nil)
	if err != nil {
		t.Fatal(err)
	}

	noPublish := f.newOperator(t, "cancel-nopublish", CapabilityPostsRead, CapabilityPostsWrite)
	_, err = f.cancelPostSchedule(f.caller(t, noPublish, methodCancelSchedule), f.op("r"), p.ID, s.PostVersion)
	if d, ok := DelegationDenialOf(err); !ok || d.Denial != DenialCapabilityDenied {
		t.Fatalf("沒有 posts.publish 不能取消：%v", err)
	}
	foreign := f.newOperator(t, "cancel-foreign")
	if _, err := f.cancelPostSchedule(f.caller(t, foreign, methodCancelSchedule), f.op("r"), p.ID, s.PostVersion); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("別家店的貼文：%v", err)
	}
	if f.pendingSchedules(t, p.ID) != 1 {
		t.Fatal("被拒絕的取消不能動到排程")
	}

	r, err := f.cancelPostSchedule(f.caller(t, o, methodCancelSchedule), f.op("店家要改期"), p.ID, s.PostVersion)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.cancelReason(t, s.Schedule.ID); got != string(social.CancelDelegationCanceled) {
		t.Fatalf("取消原因 %s", got)
	}
	if n := f.auditRows(t, sid, string(AuditPostScheduleCancel)); n != 1 || r.Post.Version != s.PostVersion+1 {
		t.Fatalf("POST_SCHEDULE_CANCEL %d 列、版本 %d", n, r.Post.Version)
	}

	again, err := f.cancelPostSchedule(f.caller(t, o, methodCancelSchedule), f.op("再按一次"), p.ID, 1)
	if err != nil || again.Post.Version != r.Post.Version {
		t.Fatalf("沒有待發布的排程時不改任何東西：%+v %v", again.Post, err)
	}
	if n := f.auditRows(t, sid, string(AuditPostScheduleCancel)); n != 2 {
		t.Fatalf("沒有變更的取消仍要有稽核列：%d", n)
	}
}

func TestDelegatedDeleteNeedsPostsDeleteAndLeavesOneHighRiskRow(t *testing.T) {
	f := build(t, true)
	o := f.newOperator(t, "delete", CapabilityPostsRead, CapabilityPostsDelete)
	sid := o.session.Session.ID
	p := f.draftPost(t, o.storeID)
	st, err := f.sellers.Store(context.Background(), o.storeID)
	if err != nil {
		t.Fatal(err)
	}
	s, err := f.realSocial.SchedulePost(context.Background(), st, social.SchedulePostInput{
		PostID: p.ID, Version: p.Version, PublishAt: f.now.Add(time.Hour), By: social.ScheduledBy{Kind: social.ScheduleByOwner},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	publisher := f.newOperator(t, "delete-publisher")
	own := f.draftPost(t, publisher.storeID)
	_, err = f.deletePost(f.caller(t, publisher, methodDelete), f.op("r"), own.ID, own.Version)
	if d, ok := DelegationDenialOf(err); !ok || d.Denial != DenialCapabilityDenied {
		t.Fatalf("posts.publish 不能刪除：%v", err)
	}
	if row := f.failedRow(t, publisher.session.Session.ID, "POST_DELETE"); row.n != 1 {
		t.Fatalf("POST_DELETE 的 FAILED %d 列", row.n)
	}
	if _, err := f.deletePost(f.caller(t, o, methodDelete), f.op("r"), own.ID, own.Version); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("別家店的貼文：%v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM social.posts WHERE id = $1 AND deleted_at IS NULL`, own.ID); n != 1 {
		t.Fatal("別家店的貼文被刪了")
	}

	if _, err := f.deletePost(f.caller(t, o, methodDelete), f.op("店家要求刪除"), p.ID, s.PostVersion); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM social.posts WHERE id = $1 AND deleted_at IS NOT NULL`, p.ID); n != 1 {
		t.Fatal("貼文沒有刪除")
	}
	if got := f.cancelReason(t, s.Schedule.ID); got != string(social.CancelDeleted) {
		t.Fatalf("取消原因 %s", got)
	}
	if n := f.count(t, `SELECT count(*) FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND action = 'POST_DELETE' AND capability = 'POSTS_DELETE' AND risk_level = 'HIGH' AND result = 'SUCCEEDED' AND resource_id = $2`,
		sid, p.ID.String()); n != 1 {
		t.Fatalf("POST_DELETE %d 列", n)
	}
}
