package social

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1/socialv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const (
	goodSession = "0196a2b0-0000-7000-8000-000000000009"
)

var (
	delegatedStore = idfixture.Store(5)
	delegatedAdmin = idfixture.Admin(31)
)

var delegatedSessID = ids.MustParse[ids.DelegationSessionID](goodSession)

type fakeSessions struct {
	sessions map[string]moddelegation.DelegationSession
	resolved []string
	admins   []ids.AdminID
	denied   []string
	touched  []ids.DelegationSessionID
}

func (f *fakeSessions) TouchDelegation(_ context.Context, id ids.DelegationSessionID) error {
	f.touched = append(f.touched, id)
	return nil
}

func (f *fakeSessions) OwnDelegationSession(_ context.Context, id ids.DelegationSessionID, adminID ids.AdminID) (moddelegation.DelegationSession, error) {
	f.resolved = append(f.resolved, id.String())
	f.admins = append(f.admins, adminID)
	v, ok := f.sessions[id.String()]
	if !ok {
		return moddelegation.DelegationSession{}, apperr.DeveloperOnly(apperr.KindNotFound, "delegation session not found")
	}
	return v, nil
}

func (f *fakeSessions) AuthorizeDelegated(_ context.Context, c moddelegation.DelegatedCaller) error {
	var err error
	switch {
	case c.Session.Status != moddelegation.DelegationActive:
		err = apperr.DeveloperOnly(apperr.KindFailedPrecondition, "delegation session ended")
	case !slices.Contains(c.Session.Capabilities, c.Method.Capability):
		err = apperr.DeveloperOnly(apperr.KindPermissionDenied, "session lacks the capability")
	}
	if err != nil {
		f.denied = append(f.denied, string(c.Method.Action))
	}
	return err
}

func delegatedSession(status moddelegation.DelegationStatus, caps ...moddelegation.Capability) moddelegation.DelegationSession {
	return moddelegation.DelegationSession{ID: delegatedSessID, Status: status, Capabilities: caps, Target: moddelegation.DelegationTarget{StoreID: delegatedStore}}
}

var allDelegatedCaps = []moddelegation.Capability{moddelegation.CapabilityPostsRead, moddelegation.CapabilityPostsWrite, moddelegation.CapabilityPostsPublish, moddelegation.CapabilityPostsDelete}

type fakeRunner struct {
	readID   string
	calls    []string
	caller   moddelegation.DelegatedCaller
	write    moddelegation.DelegatedWrite
	err      error
	failures []error
	replays  []string
}

func (f *fakeRunner) CheckDelegated(_ context.Context, c moddelegation.DelegatedCaller) error {
	if !slices.Contains(c.Session.Capabilities, c.Method.Capability) {
		return apperr.DeveloperOnly(apperr.KindPermissionDenied, "session lacks the capability")
	}
	return nil
}

func (f *fakeRunner) RecordDelegatedFailure(_ context.Context, _ moddelegation.DelegatedCaller, _ moddelegation.DelegatedWrite, cause error) {
	f.failures = append(f.failures, cause)
}

func (f *fakeRunner) RecordDelegatedReplay(_ context.Context, _ moddelegation.DelegatedCaller, w moddelegation.DelegatedWrite) error {
	f.replays = append(f.replays, w.RequestID.String())
	return nil
}

type fakeIdem struct {
	replay *idempotency.Result
	keys   []idempotency.Key
}

func (f *fakeIdem) Run(ctx context.Context, key idempotency.Key, _ []byte, _ idempotency.ErrorCodec, do func(ctx context.Context) ([]byte, error)) (idempotency.Result, error) {
	f.keys = append(f.keys, key)
	if f.replay != nil {
		return *f.replay, nil
	}
	out, err := do(ctx)
	if err != nil {
		return idempotency.Result{}, err
	}
	return idempotency.Result{Response: out}, nil
}

func (f *fakeRunner) BeginDelegatedRead(_ context.Context, c moddelegation.DelegatedCaller, resourceID string) (moddelegation.DelegatedReadTicket, seller.Store, error) {
	f.calls = append(f.calls, "read:"+string(c.Method.Action))
	f.caller = c
	f.readID = resourceID
	if f.err != nil {
		return moddelegation.DelegatedReadTicket{}, seller.Store{}, f.err
	}
	return moddelegation.DelegatedReadTicket{}, seller.Store{StoreID: c.Session.Target.StoreID}, nil
}

func (f *fakeRunner) CompleteDelegatedRead(context.Context, moddelegation.DelegatedReadTicket) error {
	return nil
}

func (f *fakeRunner) FailDelegatedRead(context.Context, moddelegation.DelegatedReadTicket, error) error {
	return nil
}

func (f *fakeRunner) BeginDelegatedWrite(_ context.Context, c moddelegation.DelegatedCaller, w moddelegation.DelegatedWrite) (moddelegation.DelegatedWriteTicket, seller.Store, *delegatedactor.Actor, error) {
	f.calls = append(f.calls, "write:"+string(c.Method.Action))
	f.caller, f.write = c, w
	if f.err != nil {
		return moddelegation.DelegatedWriteTicket{}, seller.Store{}, nil, f.err
	}
	st := seller.Store{StoreID: c.Session.Target.StoreID}
	return moddelegation.DelegatedWriteTicket{}, st, &delegatedactor.Actor{SessionID: c.Session.ID, StoreID: st.StoreID}, nil
}

func (f *fakeRunner) CompleteDelegatedWrite(context.Context, moddelegation.DelegatedWriteTicket) error {
	return nil
}

func (f *fakeRunner) FailDelegatedWrite(_ context.Context, _ moddelegation.DelegatedWriteTicket, cause error) error {
	f.failures = append(f.failures, cause)
	return nil
}

type fakePosts struct {
	Owner
	create social.CreatePostInput
	update social.UpdatePostInput
	trans  struct {
		post    uuid.UUID
		version int64
	}
	sched    social.SchedulePostInput
	canceled struct {
		post    uuid.UUID
		version int64
	}
	deleted struct {
		post    uuid.UUID
		version int64
	}
	scheduledOnly *bool
	actors        map[string]*delegatedactor.Actor
	status        social.PostStatus
	after         *social.CreatedPostCursor
	store         seller.Store
	post          social.Post
	page          social.CreatedPostPage
	publish       time.Time
	err           error
}

func (f *fakePosts) seen(method string, a *delegatedactor.Actor) {
	if f.actors == nil {
		f.actors = map[string]*delegatedactor.Actor{}
	}
	f.actors[method] = a
}

func (f *fakePosts) StoreSocialSummary(_ context.Context, st seller.Store) (social.StoreSummary, error) {
	f.store = st
	return social.StoreSummary{Posts: map[social.PostStatus]int64{social.StatusDraft: 2, social.StatusPublished: 5}, Scheduled: map[social.PostStatus]int64{social.StatusDraft: 1}}, f.err
}

func (f *fakePosts) CreatePost(_ context.Context, st seller.Store, in social.CreatePostInput, actor *delegatedactor.Actor) (social.Post, error) {
	f.seen("CreatePost", actor)
	f.store, f.create = st, in
	return f.post, f.err
}

func (f *fakePosts) UpdatePost(_ context.Context, st seller.Store, in social.UpdatePostInput, actor *delegatedactor.Actor) (social.Post, error) {
	f.seen("UpdatePost", actor)
	f.store, f.update = st, in
	return f.post, f.err
}

func (f *fakePosts) PublishPost(_ context.Context, st seller.Store, id uuid.UUID, v int64, actor *delegatedactor.Actor) (social.Post, error) {
	f.seen("PublishPost", actor)
	f.store, f.trans.post, f.trans.version = st, id, v
	return f.post, f.err
}

func (f *fakePosts) UnpublishPost(_ context.Context, st seller.Store, id uuid.UUID, v int64, actor *delegatedactor.Actor) (social.Post, error) {
	f.seen("UnpublishPost", actor)
	f.store, f.trans.post, f.trans.version = st, id, v
	return f.post, f.err
}

func (f *fakePosts) SchedulePost(_ context.Context, st seller.Store, in social.SchedulePostInput, actor *delegatedactor.Actor) (social.ScheduledPost, error) {
	f.seen("SchedulePost", actor)
	f.store, f.sched = st, in
	return social.ScheduledPost{Post: f.post, Schedule: social.Schedule{PublishAt: f.publish}}, f.err
}

func (f *fakePosts) CancelPostSchedule(_ context.Context, st seller.Store, id uuid.UUID, v int64, actor *delegatedactor.Actor) (int64, error) {
	f.seen("CancelPostSchedule", actor)
	f.store, f.canceled.post, f.canceled.version = st, id, v
	return v + 1, f.err
}

func (f *fakePosts) DeleteOwnPost(_ context.Context, st seller.Store, id uuid.UUID, v int64, actor *delegatedactor.Actor) error {
	f.seen("DeletePost", actor)
	f.store, f.deleted.post, f.deleted.version = st, id, v
	return f.err
}

func (f *fakePosts) MyPost(_ context.Context, st seller.Store, _ uuid.UUID) (social.Post, error) {
	f.store = st
	return f.post, f.err
}

func (f *fakePosts) ListMyPosts(_ context.Context, st seller.Store, status social.PostStatus, scheduled *bool, after *social.CreatedPostCursor, _ int32) (social.CreatedPostPage, error) {
	f.store, f.status, f.scheduledOnly, f.after = st, status, scheduled, after
	return f.page, f.err
}

type noBuyers struct{}

func (noBuyers) CurrentBuyerID(context.Context, ids.AccountID) (ids.BuyerID, error) {
	return ids.BuyerID{}, nil
}
func (noBuyers) BatchDisplay(context.Context, []ids.BuyerID) ([]buyer.Display, error) {
	return nil, nil
}

type delegatedCards struct{}

func (delegatedCards) ActingStore(context.Context, ids.AccountID, seller.Capability) (seller.Store, error) {
	return seller.Store{}, errors.New("this package resolves the current store, not an acting one")
}

func (delegatedCards) CurrentStore(context.Context, ids.AccountID) (seller.Store, error) {
	return seller.Store{}, nil
}

func (delegatedCards) StoreCards(_ context.Context, ids []ids.StoreID) ([]seller.StoreCard, error) {
	name := "shop"
	out := make([]seller.StoreCard, len(ids))
	for i, id := range ids {
		out[i] = seller.StoreCard{StoreID: id, StoreCode: idfixture.Number(id.UUID()), Name: &name}
	}
	return out, nil
}

func (delegatedCards) StoresBlockingBuyer(context.Context, ids.BuyerID, []ids.StoreID) (map[ids.StoreID]bool, error) {
	return nil, nil
}

type delegatedEnv struct {
	sessions *fakeSessions
	runner   *fakeRunner
	idem     *fakeIdem
	posts    *fakePosts
	client   socialv1connect.SocialAppServiceClient
	logs     *bytes.Buffer
}

func newDelegatedEnv(t *testing.T, sessions map[string]moddelegation.DelegationSession) *delegatedEnv {
	t.Helper()
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	web, err := rpc.NewWebOrigin("https://web.example.test")
	if err != nil {
		t.Fatal(err)
	}
	s := &fakeSessions{sessions: sessions}
	r := &fakeRunner{}
	p := &fakePosts{post: social.Post{ID: uuid.New(), StoreID: delegatedStore, Body: "內文", Version: 3, Status: social.StatusDraft, CreatedAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}}
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	idem := &fakeIdem{}
	h, err := NewApp(&fakeWrites{}, p, r, idem, rpc.NewCaller(noBuyers{}, delegatedCards{}), noBuyers{}, delegatedCards{}, &fakeProducts{}, images, web, logger)
	if err != nil {
		t.Fatal(err)
	}
	in, err := httpdelegation.NewInterceptor(s, logger, DelegatedDeclaration)
	if err != nil {
		t.Fatal(err)
	}
	path, handler := socialv1connect.NewSocialAppServiceHandler(h, connect.WithInterceptors(rpc.NewAccessInterceptor(testAccess), rpc.NewInterceptor(slog.New(slog.DiscardHandler), DelegatedDeclaration.Procedures()...), in))
	mux := http.NewServeMux()
	mux.Handle(path, handler)
	srv := httptest.NewServer(withTestPrincipal(mux))
	t.Cleanup(srv.Close)
	return &delegatedEnv{sessions: s, runner: r, idem: idem, posts: p, logs: logs, client: socialv1connect.NewSocialAppServiceClient(srv.Client(), srv.URL)}
}

func withTestPrincipal(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(httpdelegation.DelegationSessionHeader) != "" {
			switch r.Header.Get("X-Test-Principal") {
			case "none":
			case "account":
				r = r.WithContext(rpc.WithPrincipal(r.Context(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(5)}))
			default:
				r = r.WithContext(rpc.WithPrincipal(r.Context(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: delegatedAdmin}))
			}
		}
		next.ServeHTTP(w, r)
	})
}

func withCredential[T any](msg *T, c string) *connect.Request[T] {
	req := connect.NewRequest(msg)
	if c != "" {
		req.Header().Set(httpdelegation.DelegationSessionHeader, c)
	}
	return req
}

func v4() string {
	id := uuid.New().String()
	return id[:14] + "4" + id[15:19] + "8" + id[20:]
}

func delegatedOp() string {
	return v4()
}

func goodSessions() map[string]moddelegation.DelegationSession {
	return map[string]moddelegation.DelegationSession{goodSession: delegatedSession(moddelegation.DelegationActive, allDelegatedCaps...)}
}

func delegatedCalls(t *testing.T, e *delegatedEnv, cred string) map[string]func() error {
	t.Helper()
	id := uuid.New().String()
	ctx := t.Context()
	future := timestamppb.New(time.Now().Add(24 * time.Hour))
	return map[string]func() error{
		socialv1connect.SocialAppServiceGetStoreSocialSummaryProcedure: func() error {
			_, err := e.client.GetStoreSocialSummary(ctx, withCredential(&pb.GetStoreSocialSummaryRequest{}, cred))
			return err
		},
		socialv1connect.SocialAppServiceListMyPostsProcedure: func() error {
			_, err := e.client.ListMyPosts(ctx, withCredential(&pb.ListMyPostsRequest{}, cred))
			return err
		},
		socialv1connect.SocialAppServiceCancelPostScheduleProcedure: func() error {
			_, err := e.client.CancelPostSchedule(ctx, withCredential(&pb.CancelPostScheduleRequest{RequestId: delegatedOp(), PostId: id, Etag: "1"}, cred))
			return err
		},
		socialv1connect.SocialAppServiceDeletePostProcedure: func() error {
			_, err := e.client.DeletePost(ctx, withCredential(&pb.DeletePostRequest{RequestId: delegatedOp(), PostId: id, Etag: "1"}, cred))
			return err
		},
		socialv1connect.SocialAppServiceGetMyPostProcedure: func() error {
			_, err := e.client.GetMyPost(ctx, withCredential(&pb.GetMyPostRequest{PostId: id}, cred))
			return err
		},
		socialv1connect.SocialAppServiceCreatePostProcedure: func() error {
			_, err := e.client.CreatePost(ctx, withCredential(&pb.CreatePostRequest{RequestId: delegatedOp(), Body: "x"}, cred))
			return err
		},
		socialv1connect.SocialAppServiceUpdatePostProcedure: func() error {
			_, err := e.client.UpdatePost(ctx, withCredential(&pb.UpdatePostRequest{RequestId: delegatedOp(), Post: &pb.Post{Id: id, Etag: "1", Body: "x"}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"body"}}}, cred))
			return err
		},
		socialv1connect.SocialAppServicePublishPostProcedure: func() error {
			_, err := e.client.PublishPost(ctx, withCredential(&pb.PublishPostRequest{RequestId: delegatedOp(), PostId: id, Etag: "1"}, cred))
			return err
		},
		socialv1connect.SocialAppServiceUnpublishPostProcedure: func() error {
			_, err := e.client.UnpublishPost(ctx, withCredential(&pb.UnpublishPostRequest{RequestId: delegatedOp(), PostId: id, Etag: "1"}, cred))
			return err
		},
		socialv1connect.SocialAppServiceSchedulePostProcedure: func() error {
			_, err := e.client.SchedulePost(ctx, withCredential(&pb.SchedulePostRequest{RequestId: delegatedOp(), PostId: id, Etag: "1", PublishTime: future}, cred))
			return err
		},
	}
}

func TestEveryDelegatedMethodReachesTheComponentWithAGoodSession(t *testing.T) {
	e := newDelegatedEnv(t, goodSessions())
	all := delegatedCalls(t, e, goodSession)
	if len(all) != len(DelegatedDeclaration.Methods) {
		t.Fatalf("測試涵蓋 %d 個方法，宣告 %d 個", len(all), len(DelegatedDeclaration.Methods))
	}
	for proc, do := range all {
		before := len(e.runner.calls)
		if err := do(); err != nil {
			t.Errorf("%s：%v", proc, err)
		}
		if len(e.runner.calls) != before+1 {
			t.Errorf("%s 沒有到元件", proc)
		}
		if want := DelegatedDeclaration.Methods[proc]; e.runner.caller.Method != want {
			t.Errorf("%s 交給元件的方法宣告 = %+v，預期 %+v", proc, e.runner.caller.Method, want)
		}
	}
	for _, m := range []string{"CreatePost", "UpdatePost", "PublishPost", "UnpublishPost", "SchedulePost"} {
		if a := e.posts.actors[m]; a == nil || a.SessionID != delegatedSessID {
			t.Errorf("代行的 %s 傳給 social 的代行者 = %+v，預期元件交來的那一個", m, a)
		}
	}
	if len(e.sessions.resolved) != len(all) || slices.ContainsFunc(e.sessions.admins, func(id ids.AdminID) bool { return id != delegatedAdmin }) {
		t.Fatalf("解析 %v（管理員 %v），預期每個請求以登入的管理員解析 1 次", e.sessions.resolved, e.sessions.admins)
	}
	if len(e.sessions.touched) != len(all) {
		t.Fatalf("成功的請求順延 %d 次，預期 %d 次", len(e.sessions.touched), len(all))
	}
	if len(e.sessions.denied) != 0 {
		t.Fatalf("好的 session 不該被拒絕：%v", e.sessions.denied)
	}
}

func TestAnUnknownOrMalformedSessionIDIsNotFound(t *testing.T) {
	e := newDelegatedEnv(t, goodSessions())
	for _, id := range []string{"0196a2b0-0000-7000-8000-000000000012", "not-a-uuid", "9", strings.ReplaceAll(goodSession, "-", "")} {
		for proc, do := range delegatedCalls(t, e, id) {
			if err := do(); connect.CodeOf(err) != connect.CodeNotFound {
				t.Errorf("%s %s：%v，預期 not_found", proc, id, err)
			}
		}
	}
	if len(e.runner.calls) != 0 || len(e.sessions.denied) != 0 {
		t.Fatalf("不該到元件或授權：%v %v", e.runner.calls, e.sessions.denied)
	}
}

func TestADelegationHeaderNeedsAnAdminLogin(t *testing.T) {
	e := newDelegatedEnv(t, goodSessions())
	for principal, want := range map[string]connect.Code{"account": connect.CodePermissionDenied, "none": connect.CodeUnauthenticated} {
		req := withCredential(&pb.ListMyPostsRequest{}, goodSession)
		req.Header().Set("X-Test-Principal", principal)
		if _, err := e.client.ListMyPosts(t.Context(), req); connect.CodeOf(err) != want {
			t.Errorf("%s：%v，預期 %v", principal, err, want)
		}
	}
	if len(e.runner.calls) != 0 || len(e.sessions.resolved) != 0 {
		t.Fatalf("不該解析代行 session 或到元件：%v %v", e.sessions.resolved, e.runner.calls)
	}
}

func TestWithoutAnyCredentialTheDelegatedPathIsNotEntered(t *testing.T) {
	e := newDelegatedEnv(t, goodSessions())
	for proc, do := range delegatedCalls(t, e, "") {
		if err := do(); connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Errorf("%s：%v，預期 unauthenticated（沒有登入也沒有代行標頭）", proc, err)
		}
	}
	if len(e.runner.calls) != 0 || len(e.sessions.resolved) != 0 {
		t.Fatalf("不該到元件或解析代行 session：%v %v", e.runner.calls, e.sessions.resolved)
	}
}

func TestEndedSessionsAreRejectedAndAudited(t *testing.T) {
	for _, status := range []moddelegation.DelegationStatus{moddelegation.DelegationRevoked, moddelegation.DelegationExpired} {
		e := newDelegatedEnv(t, map[string]moddelegation.DelegationSession{goodSession: delegatedSession(status, allDelegatedCaps...)})
		for proc, do := range delegatedCalls(t, e, goodSession) {
			if err := do(); connect.CodeOf(err) != connect.CodeFailedPrecondition {
				t.Errorf("%s 的 session（%s）：%v，預期 failed_precondition", proc, status, err)
			}
		}
		if len(e.runner.calls) != 0 {
			t.Fatalf("%s 的 session 不該到元件：%v", status, e.runner.calls)
		}
		if len(e.sessions.touched) != 0 {
			t.Fatalf("%s：被拒絕的請求不該算活動（順延閒置逾時）：%v", status, e.sessions.touched)
		}
		if len(e.sessions.denied) != len(DelegatedDeclaration.Methods) || !slices.Contains(e.sessions.denied, "POST_READ") {
			t.Fatalf("%s：被拒絕的請求 %v，預期每個方法一次（含讀取的 POST_READ）", status, e.sessions.denied)
		}
	}
}

func TestMissingCapabilityIsRejected(t *testing.T) {
	for proc, method := range DelegatedDeclaration.Methods {
		var caps []moddelegation.Capability
		for _, c := range allDelegatedCaps {
			if c != method.Capability {
				caps = append(caps, c)
			}
		}
		e := newDelegatedEnv(t, map[string]moddelegation.DelegationSession{goodSession: delegatedSession(moddelegation.DelegationActive, caps...)})
		err := delegatedCalls(t, e, goodSession)[proc]()
		if connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("%s 缺 %s：%v，預期 permission_denied", proc, method.Capability, err)
		}
		if len(e.runner.calls) != 0 {
			t.Errorf("%s 缺 %s 不該到元件：%v", proc, method.Capability, e.runner.calls)
		}
		if len(e.sessions.denied) != 1 || e.sessions.denied[0] != string(method.Action) {
			t.Errorf("%s 缺 %s：被拒絕的稽核動作 %v，預期 [%s]", proc, method.Capability, e.sessions.denied, method.Action)
		}
	}
}

func TestCapabilitiesAndActionsAreDeclaredPerMethod(t *testing.T) {
	want := map[string]moddelegation.DelegatedMethod{
		"GetStoreSocialSummary": postMethod(moddelegation.CapabilityPostsRead, moddelegation.AuditPostRead),
		"ListMyPosts":           postMethod(moddelegation.CapabilityPostsRead, moddelegation.AuditPostRead),
		"GetMyPost":             postMethod(moddelegation.CapabilityPostsRead, moddelegation.AuditPostRead),
		"CreatePost":            postMethod(moddelegation.CapabilityPostsWrite, moddelegation.AuditPostCreate),
		"UpdatePost":            postMethod(moddelegation.CapabilityPostsWrite, moddelegation.AuditPostUpdate),
		"PublishPost":           postMethod(moddelegation.CapabilityPostsPublish, moddelegation.AuditPostPublish),
		"UnpublishPost":         postMethod(moddelegation.CapabilityPostsPublish, moddelegation.AuditPostUnpublish),
		"SchedulePost":          postMethod(moddelegation.CapabilityPostsPublish, moddelegation.AuditPostSchedule),
		"CancelPostSchedule":    postMethod(moddelegation.CapabilityPostsPublish, moddelegation.AuditPostScheduleCancel),
		"DeletePost":            postMethod(moddelegation.CapabilityPostsDelete, moddelegation.AuditPostDelete),
	}
	methods := DelegatedDeclaration.Service.Methods()
	for i := range methods.Len() {
		name := string(methods.Get(i).Name())
		got, ok := DelegatedDeclaration.Methods["/hawkr.social.v1.SocialAppService/"+name]
		if _, expected := want[name]; ok != expected {
			t.Errorf("%s：代行宣告 = %v，預期 %v", name, ok, expected)
			continue
		}
		if got != want[name] {
			t.Errorf("%s：宣告 %+v，預期 %+v", name, got, want[name])
		}
	}
}

func TestStartupRejectsMissingOrExtraDeclarations(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	clone := func() httpdelegation.Declaration {
		d := DelegatedDeclaration
		d.Methods = maps.Clone(DelegatedDeclaration.Methods)
		d.NotDelegable = maps.Clone(DelegatedDeclaration.NotDelegable)
		return d
	}
	missing := clone()
	delete(missing.Methods, socialv1connect.SocialAppServiceSchedulePostProcedure)
	if _, err := httpdelegation.NewInterceptor(&fakeSessions{}, logger, missing); err == nil {
		t.Error("少一列宣告應該不能啟動")
	}
	extra := clone()
	extra.Methods["/hawkr.social.v1.SocialAppService/Gone"] = postMethod(moddelegation.CapabilityPostsRead, moddelegation.AuditPostRead)
	if _, err := httpdelegation.NewInterceptor(&fakeSessions{}, logger, extra); err == nil {
		t.Error("多一列宣告應該不能啟動")
	}
	bad := clone()
	bad.Methods[socialv1connect.SocialAppServiceGetMyPostProcedure] = postMethod("posts.fly", moddelegation.AuditPostRead)
	if _, err := httpdelegation.NewInterceptor(&fakeSessions{}, logger, bad); err == nil {
		t.Error("不存在的能力應該不能啟動")
	}
	noAction := clone()
	noAction.Methods[socialv1connect.SocialAppServiceGetMyPostProcedure] = moddelegation.DelegatedMethod{Capability: moddelegation.CapabilityPostsRead}
	if _, err := httpdelegation.NewInterceptor(&fakeSessions{}, logger, noAction); err == nil {
		t.Error("沒有稽核動作的宣告應該不能啟動")
	}
	if _, err := httpdelegation.NewInterceptor(nil, logger, DelegatedDeclaration); err == nil {
		t.Error("沒有 Sessions 應該不能啟動")
	}
	if _, err := httpdelegation.NewInterceptor(&fakeSessions{}, nil, DelegatedDeclaration); err == nil {
		t.Error("沒有 Logger 應該不能啟動")
	}
}

func TestOnlyReadsAreNoSideEffects(t *testing.T) {
	reads := []string{"ListMyPosts", "GetMyPost", "GetStoreSocialSummary"}
	methods := DelegatedDeclaration.Service.Methods()
	seen := 0
	for i := range methods.Len() {
		m := methods.Get(i)
		if _, delegated := DelegatedDeclaration.Methods["/"+string(DelegatedDeclaration.Service.FullName())+"/"+string(m.Name())]; !delegated {
			continue
		}
		opts, _ := m.Options().(*descriptorpb.MethodOptions)
		no := opts.GetIdempotencyLevel() == descriptorpb.MethodOptions_NO_SIDE_EFFECTS
		if slices.Contains(reads, string(m.Name())) {
			seen++
			if !no {
				t.Errorf("%s 是讀取，要標 NO_SIDE_EFFECTS", m.FullName())
			}
		} else if no {
			t.Errorf("%s 是寫入，不能標 NO_SIDE_EFFECTS", m.FullName())
		}
	}
	if seen != len(reads) {
		t.Fatalf("只找到 %d 個讀取方法", seen)
	}
}

func TestWritesRequireAUUIDv4RequestID(t *testing.T) {
	e := newDelegatedEnv(t, goodSessions())
	id := uuid.New().String()
	bad := map[string]string{
		"沒有 request_id": "",
		"不是 UUIDv4":     uuid.New().String()[:14] + "1" + uuid.New().String()[15:],
	}
	for name, requestID := range bad {
		_, err := e.client.PublishPost(t.Context(), withCredential(&pb.PublishPostRequest{RequestId: requestID, PostId: id, Etag: "1"}, goodSession))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s：%v，預期 invalid_argument", name, err)
		}
	}
	if len(e.runner.calls) != 0 {
		t.Fatalf("不合法的 request_id 不該到元件：%v", e.runner.calls)
	}
}
func TestCreatePassesTheRequestIDAndTheSessionToTheComponent(t *testing.T) {
	e := newDelegatedEnv(t, goodSessions())
	requestID := delegatedOp()
	resp, err := e.client.CreatePost(t.Context(), withCredential(&pb.CreatePostRequest{RequestId: requestID, Body: "新貼文", HashtagInputs: []string{"#a"}, ImageStagedToken: "tok"}, goodSession))
	if err != nil {
		t.Fatal(err)
	}
	w := e.runner.write
	if w.RequestID.String() != requestID {
		t.Fatalf("write = %+v", w)
	}
	if e.posts.create.Body != "新貼文" || e.posts.create.ImageToken != "tok" || !slices.Equal(e.posts.create.Hashtags, []string{"#a"}) {
		t.Fatalf("create = %+v", e.posts.create)
	}
	if e.runner.caller.Session.ID != delegatedSessID || e.posts.store.StoreID != delegatedStore {
		t.Fatalf("caller = %+v、店家 %+v", e.runner.caller, e.posts.store)
	}
	if resp.Msg.GetPost().GetBody() != e.posts.post.Body {
		t.Fatalf("response = %v", resp.Msg)
	}
}
func TestUpdateMergesOnlyTheMaskedFields(t *testing.T) {
	e := newDelegatedEnv(t, goodSessions())
	id := uuid.New()
	_, err := e.client.UpdatePost(t.Context(), withCredential(&pb.UpdatePostRequest{
		RequestId: delegatedOp(), Post: &pb.Post{Id: id.String(), Etag: "7", Body: "新內文", HashtagInputs: []string{"x"}}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"body"}},
	}, goodSession))
	if err != nil {
		t.Fatal(err)
	}
	u := e.posts.update
	if u.PostID != id || u.Version != 7 || u.Body == nil || *u.Body != "新內文" || u.Hashtags != nil || u.SetProduct || u.ClearImage || u.ImageToken != "" {
		t.Fatalf("update = %+v", u)
	}
	if e.runner.write.ResourceID != id.String() || e.runner.write.Version == nil || *e.runner.write.Version != 7 {
		t.Fatalf("稽核的資源與版本 = %+v", e.runner.write)
	}
	for name, req := range map[string]*pb.UpdatePostRequest{
		"沒有 mask": {RequestId: delegatedOp(), Post: &pb.Post{Id: id.String(), Etag: "1"}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"etag"}}},
		"不能改的欄位":  {RequestId: delegatedOp(), Post: &pb.Post{Id: id.String(), Etag: "1"}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"like_count"}}},
		"沒有 etag": {RequestId: delegatedOp(), Post: &pb.Post{Id: id.String()}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"body"}}},
	} {
		e.runner.calls = nil
		if _, err := e.client.UpdatePost(t.Context(), withCredential(req, goodSession)); connect.CodeOf(err) != connect.CodeInvalidArgument || len(e.runner.calls) != 0 {
			t.Errorf("%s：%v，呼叫 %v", name, err, e.runner.calls)
		}
	}
}

func TestSchedulePassesTheTimeAndReturnsTheScheduledTime(t *testing.T) {
	e := newDelegatedEnv(t, goodSessions())
	at := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	e.posts.publish = at
	id := uuid.New()
	resp, err := e.client.SchedulePost(t.Context(), withCredential(&pb.SchedulePostRequest{RequestId: delegatedOp(), PostId: id.String(), Etag: "2", PublishTime: timestamppb.New(at)}, goodSession))
	if err != nil {
		t.Fatal(err)
	}
	s := e.posts.sched
	if s.PostID != id || s.Version != 2 || !s.PublishAt.Equal(at) || !resp.Msg.GetPublishTime().AsTime().Equal(at) {
		t.Fatalf("sched = %+v、回應 %v", s, resp.Msg)
	}
	if s.By.Kind != social.ScheduleByDelegation || s.By.Ref != goodSession {
		t.Fatalf("排程的發起者 = %+v，預期 DELEGATION 與 session ID", s.By)
	}
	if _, err := e.client.SchedulePost(t.Context(), withCredential(&pb.SchedulePostRequest{RequestId: delegatedOp(), PostId: id.String(), Etag: "2"}, goodSession)); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("沒有 publish_time：%v", err)
	}
}

func TestReplayAnswersFromTheIdempotencyRecordWithoutCallingSocialAndAuditsTheAttempt(t *testing.T) {
	e := newDelegatedEnv(t, goodSessions())
	first := e.posts.post.ID.String()
	stored, err := proto.Marshal(&pb.CreatePostResponse{Post: &pb.Post{Id: first, Body: "第一次的結果"}})
	if err != nil {
		t.Fatal(err)
	}
	e.posts.err = apperr.DeveloperOnly(apperr.KindNotFound, "post deleted")
	e.idem.replay = &idempotency.Result{Replayed: true, Response: stored}
	op := delegatedOp()
	resp, err := e.client.CreatePost(t.Context(), withCredential(&pb.CreatePostRequest{RequestId: op, Body: "x"}, goodSession))
	if err != nil || resp.Msg.GetPost().GetId() != first || resp.Msg.GetPost().GetBody() != "第一次的結果" {
		t.Fatalf("重送 = %v %v，預期冪等紀錄存下的回應", resp, err)
	}
	if e.posts.create.Body != "" || slices.Contains(e.runner.calls, "write:"+string(moddelegation.AuditPostCreate)) {
		t.Fatal("重送不得再呼叫 social 的寫入")
	}
	if !slices.Equal(e.runner.replays, []string{op}) || len(e.runner.failures) != 0 {
		t.Fatalf("重送的稽核 = %v、失敗 %v，預期一列重送", e.runner.replays, e.runner.failures)
	}
}

func TestReplayOfAStoredBusinessErrorIsAuditedAsAReplayNotAFailure(t *testing.T) {
	e := newDelegatedEnv(t, goodSessions())
	stored, err := proto.Marshal(&status.Status{Code: int32(connect.CodeNotFound), Message: "貼文已刪除"})
	if err != nil {
		t.Fatal(err)
	}
	e.idem.replay = &idempotency.Result{Replayed: true, Error: stored, ErrorKind: apperr.KindNotFound.String()}
	op := delegatedOp()
	_, err = e.client.CreatePost(t.Context(), withCredential(&pb.CreatePostRequest{RequestId: op, Body: "x"}, goodSession))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("重送 = %v，預期回存下的 NOT_FOUND", err)
	}
	if !slices.Equal(e.runner.replays, []string{op}) || len(e.runner.failures) != 0 {
		t.Fatalf("重送的稽核 = %v、失敗 %v，預期一列重送、沒有失敗列", e.runner.replays, e.runner.failures)
	}
}

func TestListPassesStatusAndCursorAndPages(t *testing.T) {
	e := newDelegatedEnv(t, goodSessions())
	last := social.Post{ID: uuid.New(), StoreID: delegatedStore, Version: 1, Status: social.StatusPublished, CreatedAt: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)}
	e.posts.page = social.CreatedPostPage{Posts: []social.Post{e.posts.post, last}, Next: &social.CreatedPostCursor{CreatedAt: last.CreatedAt, ID: last.ID}}
	resp, err := e.client.ListMyPosts(t.Context(), withCredential(&pb.ListMyPostsRequest{Status: pb.PostStatus_POST_STATUS_DRAFT}, goodSession))
	if err != nil {
		t.Fatal(err)
	}
	if e.posts.status != social.StatusDraft || e.posts.after != nil || len(resp.Msg.GetPosts()) != 2 || resp.Msg.GetNextPageToken() == "" {
		t.Fatalf("status %q after %v 回應 %v", e.posts.status, e.posts.after, resp.Msg)
	}
	e.posts.page.Next = nil
	if _, err := e.client.ListMyPosts(t.Context(), withCredential(&pb.ListMyPostsRequest{Status: pb.PostStatus_POST_STATUS_DRAFT, PageToken: resp.Msg.GetNextPageToken()}, goodSession)); err != nil {
		t.Fatal(err)
	}
	if e.posts.after == nil || e.posts.after.ID != last.ID {
		t.Fatalf("游標 = %v", e.posts.after)
	}
	if _, err := e.client.ListMyPosts(t.Context(), withCredential(&pb.ListMyPostsRequest{PageToken: resp.Msg.GetNextPageToken()}, goodSession)); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("換 status 的 token：%v", err)
	}
	if _, err := e.client.ListMyPosts(t.Context(), withCredential(&pb.ListMyPostsRequest{Status: pb.PostStatus(99)}, goodSession)); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("未知的 status：%v", err)
	}
}

func TestComponentAndSocialErrorsReachTheClientWithTheirKind(t *testing.T) {
	e := newDelegatedEnv(t, goodSessions())
	e.runner.err = apperr.DeveloperOnly(apperr.KindFailedPrecondition, "request_id reused with a different request")
	_, err := e.client.PublishPost(t.Context(), withCredential(&pb.PublishPostRequest{RequestId: delegatedOp(), PostId: uuid.New().String(), Etag: "1"}, goodSession))
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("request_id 用在不同內容：%v，預期 failed_precondition", err)
	}
	if len(e.sessions.touched) != 0 {
		t.Fatalf("元件內被拒絕的請求不該算活動：%v", e.sessions.touched)
	}
	e.runner.err = nil
	e.posts.err = apperr.DeveloperOnly(apperr.KindNotFound, "post not found")
	_, err = e.client.GetMyPost(t.Context(), withCredential(&pb.GetMyPostRequest{PostId: uuid.New().String()}, goodSession))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("social 的 not_found：%v", err)
	}
}

func TestWriteDeclarationsAgreeWithTheAuditSubscriberMapping(t *testing.T) {
	emits := map[string][]any{
		"CreatePost":    {social.PostCreated{}},
		"UpdatePost":    {social.PostUpdated{}},
		"PublishPost":   {social.PostPublished{}, social.PostPublishRepeated{}},
		"UnpublishPost": {social.PostUnpublished{}, social.PostUnpublishRepeated{}},
		"SchedulePost":  {social.PostScheduled{}},
	}
	for name, events := range emits {
		decl := DelegatedDeclaration.Methods["/hawkr.social.v1.SocialAppService/"+name]
		for _, e := range events {
			w, ok := moddelegation.PostWriteFor(e)
			if !ok || decl.Capability != w.Capability || decl.Action != w.Action {
				t.Errorf("%s：宣告 (%s, %s)，%T 的訂閱者寫 (%s, %s)", name, decl.Capability, decl.Action, e, w.Capability, w.Action)
			}
		}
	}
	if len(emits) != 5 {
		t.Fatal("寫入方法的清單要涵蓋 Create、Update、Publish、Unpublish、Schedule")
	}
}

func TestDelegatedCreateWithPublishNeedsThePublishCapability(t *testing.T) {
	writeOnly := map[string]moddelegation.DelegationSession{goodSession: delegatedSession(moddelegation.DelegationActive, moddelegation.CapabilityPostsRead, moddelegation.CapabilityPostsWrite)}
	e := newDelegatedEnv(t, writeOnly)
	if _, err := e.client.CreatePost(t.Context(), withCredential(&pb.CreatePostRequest{RequestId: delegatedOp(), Body: "x"}, goodSession)); err != nil {
		t.Fatalf("不發布的建立只需要 posts.write：%v", err)
	}
	e.runner.calls = nil
	e.posts.create = social.CreatePostInput{}
	_, err := e.client.CreatePost(t.Context(), withCredential(&pb.CreatePostRequest{RequestId: delegatedOp(), Body: "x", Release: publishNow()}, goodSession))
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("缺 posts.publish 的建立並發布：%v，預期 permission_denied", err)
	}
	if len(e.runner.calls) != 0 || e.posts.create.Body != "" || len(e.runner.failures) != 1 {
		t.Fatalf("被拒絕的建立並發布不得到 social：calls=%v create=%+v failures=%v，且要記一列失敗", e.runner.calls, e.posts.create, e.runner.failures)
	}

	ok := newDelegatedEnv(t, goodSessions())
	if _, err := ok.client.CreatePost(t.Context(), withCredential(&pb.CreatePostRequest{RequestId: delegatedOp(), Body: "x", Release: publishNow()}, goodSession)); err != nil {
		t.Fatal(err)
	}
	if !ok.posts.create.Publish || ok.runner.caller.Method.Capability != moddelegation.CapabilityPostsPublish || ok.runner.caller.Method.Action != moddelegation.AuditPostCreate {
		t.Fatalf("create = %+v、交給元件的宣告 %+v，預期 publish 與 (posts.publish, POST_CREATE)", ok.posts.create, ok.runner.caller.Method)
	}
}

func TestDelegatedCreateWithAPublishTimeNeedsThePublishCapability(t *testing.T) {
	at := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)
	writeOnly := map[string]moddelegation.DelegationSession{goodSession: delegatedSession(moddelegation.DelegationActive, moddelegation.CapabilityPostsRead, moddelegation.CapabilityPostsWrite)}
	denied := newDelegatedEnv(t, writeOnly)
	_, err := denied.client.CreatePost(t.Context(), withCredential(&pb.CreatePostRequest{RequestId: delegatedOp(), Body: "x", Release: publishAt(at)}, goodSession))
	if connect.CodeOf(err) != connect.CodePermissionDenied || len(denied.runner.calls) != 0 || denied.posts.create.Body != "" || len(denied.runner.failures) != 1 {
		t.Fatalf("缺 posts.publish 的建立並排程：%v calls=%v", err, denied.runner.calls)
	}

	e := newDelegatedEnv(t, goodSessions())
	if _, err := e.client.CreatePost(t.Context(), withCredential(&pb.CreatePostRequest{RequestId: delegatedOp(), Body: "x", Release: publishAt(at)}, goodSession)); err != nil {
		t.Fatal(err)
	}
	in := e.posts.create
	if in.Publish || in.Schedule == nil || !in.Schedule.PublishAt.Equal(at) || in.Schedule.By != (social.ScheduledBy{Kind: social.ScheduleByDelegation, Ref: delegatedSessID.String()}) {
		t.Fatalf("create = %+v", in)
	}
	if e.runner.caller.Method.Capability != moddelegation.CapabilityPostsPublish || e.runner.caller.Method.Action != moddelegation.AuditPostCreate || e.posts.actors["CreatePost"] == nil {
		t.Fatalf("交給元件的宣告 %+v", e.runner.caller.Method)
	}
}

func TestDelegatedDeleteNeedsItsOwnCapabilityAndAnEtag(t *testing.T) {
	id := uuid.New()
	noDelete := map[string]moddelegation.DelegationSession{goodSession: delegatedSession(moddelegation.DelegationActive, moddelegation.CapabilityPostsRead, moddelegation.CapabilityPostsWrite, moddelegation.CapabilityPostsPublish)}
	denied := newDelegatedEnv(t, noDelete)
	_, err := denied.client.DeletePost(t.Context(), withCredential(&pb.DeletePostRequest{RequestId: delegatedOp(), PostId: id.String(), Etag: "3"}, goodSession))
	if connect.CodeOf(err) != connect.CodePermissionDenied || len(denied.runner.calls) != 0 || denied.posts.deleted.post != (uuid.UUID{}) {
		t.Fatalf("只有發布能力不能刪除：%v calls=%v", err, denied.runner.calls)
	}

	e := newDelegatedEnv(t, goodSessions())
	_, err = e.client.DeletePost(t.Context(), withCredential(&pb.DeletePostRequest{RequestId: delegatedOp(), PostId: id.String()}, goodSession))
	if connect.CodeOf(err) != connect.CodeInvalidArgument || len(e.runner.calls) != 0 {
		t.Fatalf("代行刪除要帶 etag：%v", err)
	}
	if _, err := e.client.DeletePost(t.Context(), withCredential(&pb.DeletePostRequest{RequestId: delegatedOp(), PostId: id.String(), Etag: "3"}, goodSession)); err != nil {
		t.Fatal(err)
	}
	if e.posts.deleted.post != id || e.posts.deleted.version != 3 || e.posts.actors["DeletePost"] == nil || e.posts.store.StoreID != delegatedStore {
		t.Fatalf("delete = %+v", e.posts.deleted)
	}
}

func TestDelegatedCancelScheduleCarriesTheActor(t *testing.T) {
	e := newDelegatedEnv(t, goodSessions())
	id := uuid.New()
	resp, err := e.client.CancelPostSchedule(t.Context(), withCredential(&pb.CancelPostScheduleRequest{RequestId: delegatedOp(), PostId: id.String(), Etag: "3"}, goodSession))
	if err != nil {
		t.Fatal(err)
	}
	if resp.Msg.GetEtag() != "4" || e.posts.canceled.post != id || e.posts.canceled.version != 3 || e.posts.actors["CancelPostSchedule"] == nil {
		t.Fatalf("etag %q、cancel = %+v", resp.Msg.GetEtag(), e.posts.canceled)
	}
}

func TestDelegatedMethodsOfTheSameServiceAreNotDelegableWhenUndeclared(t *testing.T) {
	e := newDelegatedEnv(t, goodSessions())
	for _, call := range []func() error{
		func() error {
			_, err := e.client.ListStoreComments(t.Context(), withCredential(&pb.ListStoreCommentsRequest{}, goodSession))
			return err
		},
		func() error {
			_, err := e.client.LikePost(t.Context(), withCredential(&pb.LikePostRequest{PostId: uuid.New().String()}, goodSession))
			return err
		},
	} {
		if connect.CodeOf(call()) != connect.CodePermissionDenied {
			t.Error("沒有代行宣告的方法帶代行憑證要 permission_denied")
		}
	}
	if len(e.runner.calls) != 0 {
		t.Fatalf("不得到元件：%v", e.runner.calls)
	}
}

func TestDelegatedSummaryIsReadForTheSessionStoreAndNeedsPostsRead(t *testing.T) {
	e := newDelegatedEnv(t, goodSessions())
	resp, err := e.client.GetStoreSocialSummary(t.Context(), withCredential(&pb.GetStoreSocialSummaryRequest{}, goodSession))
	if err != nil {
		t.Fatal(err)
	}
	if e.posts.store.StoreID != delegatedStore {
		t.Fatalf("查的店 %s，預期 session 的 %s", e.posts.store.StoreID, delegatedStore)
	}
	got, scheduled := map[pb.PostStatus]int64{}, map[pb.PostStatus]int64{}
	for _, c := range resp.Msg.GetPostCounts() {
		got[c.GetStatus()], scheduled[c.GetStatus()] = c.GetCount(), c.GetScheduledCount()
	}
	if got[pb.PostStatus_POST_STATUS_DRAFT] != 2 || got[pb.PostStatus_POST_STATUS_PUBLISHED] != 5 || scheduled[pb.PostStatus_POST_STATUS_DRAFT] != 1 {
		t.Fatalf("回應 %v scheduled=%v", got, scheduled)
	}
	if len(resp.Msg.GetPostCounts()) != len(social.PostStatusValues()) {
		t.Fatalf("每個狀態一項，得到 %d 項", len(resp.Msg.GetPostCounts()))
	}

	noRead := newDelegatedEnv(t, map[string]moddelegation.DelegationSession{goodSession: delegatedSession(moddelegation.DelegationActive, moddelegation.CapabilityPostsWrite)})
	_, err = noRead.client.GetStoreSocialSummary(t.Context(), withCredential(&pb.GetStoreSocialSummaryRequest{}, goodSession))
	if connect.CodeOf(err) != connect.CodePermissionDenied || len(noRead.runner.calls) != 0 {
		t.Fatalf("缺 posts.read：%v calls=%v，預期 permission_denied 且不到元件", err, noRead.runner.calls)
	}
}

func TestSingleReadPassesThePostIDAndListsPassNone(t *testing.T) {
	e := newDelegatedEnv(t, goodSessions())
	id := uuid.New().String()
	if _, err := e.client.GetMyPost(t.Context(), withCredential(&pb.GetMyPostRequest{PostId: id}, goodSession)); err != nil {
		t.Fatal(err)
	}
	if e.runner.readID != id {
		t.Fatalf("單筆讀取的資源 ID = %q，預期 %q", e.runner.readID, id)
	}
	if _, err := e.client.ListMyPosts(t.Context(), withCredential(&pb.ListMyPostsRequest{}, goodSession)); err != nil {
		t.Fatal(err)
	}
	if e.runner.readID != "" {
		t.Fatalf("列表讀取的資源 ID = %q，預期空", e.runner.readID)
	}
}
