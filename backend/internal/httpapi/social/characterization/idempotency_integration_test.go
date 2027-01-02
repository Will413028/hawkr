//go:build integration

package characterization

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1/socialv1connect"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

type delegatedPostSession struct {
	by     media.Uploader
	id     ids.DelegationSessionID
	client socialv1connect.SocialAppServiceClient
}

func (m *monolith) delegatedStore(t *testing.T) ids.StoreID {
	t.Helper()
	account, _, err := m.identity.DevNewSession(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	store, err := sellerfixture.ExposableStore(t.Context(), m.db, account, time.Now(), shippingfixture.DefaultProfile(m.db, func() time.Time { return time.Now() }))
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func (m *monolith) delegatePosts(t *testing.T, key string, store ids.StoreID) delegatedPostSession {
	t.Helper()
	return m.delegatePostsWith(t, key, store, delegation.CapabilityPostsRead, delegation.CapabilityPostsWrite)
}

func (m *monolith) delegatePostsWith(t *testing.T, key string, store ids.StoreID, caps ...delegation.Capability) delegatedPostSession {
	t.Helper()
	ctx := t.Context()
	a, err := m.identity.Authenticate(ctx, m.adminToken)
	if err != nil {
		t.Fatal(err)
	}
	admin := a.Principal.AdminID
	if _, err := m.delegation.GrantDelegationAuthorization(ctx, delegation.DelegationAuthorizationChange{
		AdminID: admin, StoreID: store, Source: delegation.AuthorizationContract, SourceReference: "CT-2026-" + key,
		Capabilities: caps, OperationReason: "合約簽署", RequestID: "grant-" + key,
	}); err != nil {
		t.Fatal(err)
	}
	started, err := m.delegation.StartDelegation(ctx, delegation.StartDelegationInput{
		AdminID: admin, StoreID: store, Reason: delegation.ReasonSellerRequest, CaseReference: "HK-2026-" + key,
		Capabilities: caps, TTLSeconds: 1800, RequestID: "start-" + key, CorrelationID: "corr-" + key, UserAgent: "integration-test",
	})
	if err != nil {
		t.Fatal(err)
	}
	id := started.Session.ID
	header := connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			req.Header().Set("Authorization", "Bearer "+m.adminToken)
			req.Header().Set(httpdelegation.DelegationSessionHeader, id.String())
			return next(ctx, req)
		}
	})
	return delegatedPostSession{id: id, by: media.Uploader{AdminID: admin, Store: store}, client: socialv1connect.NewSocialAppServiceClient(m.srv.Client(), m.srv.URL, connect.WithInterceptors(header))}
}

func (m *monolith) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := m.db.Pool().QueryRow(t.Context(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (m *monolith) attempts(t *testing.T, sessionID ids.DelegationSessionID, requestID string) map[string]int {
	t.Helper()
	rows, err := m.db.Pool().Query(t.Context(), `SELECT result || ':' || COALESCE(failure_reason, '') FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND request_id = $2`, sessionID, requestID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]int{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		got[k]++
	}
	return got
}

func reasonOf(err error) string {
	var ce *connect.Error
	if !errors.As(err, &ce) {
		return ""
	}
	for _, d := range ce.Details() {
		v, derr := d.Value()
		if info, ok := v.(*errdetails.ErrorInfo); derr == nil && ok {
			return info.GetReason()
		}
	}
	return ""
}

func TestDelegatedPostRetryReturnsTheFirstResponse(t *testing.T) {
	m := startMonolith(t)
	ctx := t.Context()
	store := m.delegatedStore(t)
	s := m.delegatePosts(t, "post-idem", store)

	rid := uuid.NewV4().String()
	req := &pb.CreatePostRequest{RequestId: rid, Body: "代行重送 " + rid, ImageStagedToken: m.uploads.Public(t, s.by, image()).Token}
	first, err := s.client.CreatePost(ctx, connect.NewRequest(req))
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.client.CreatePost(ctx, connect.NewRequest(req))
	if err != nil || !proto.Equal(again.Msg, first.Msg) {
		t.Fatalf("同鍵重送 = %v，預期第一次的回應", err)
	}
	if n := m.count(t, `SELECT count(*) FROM social.posts WHERE store_id = $1`, store); n != 1 {
		t.Fatalf("貼文數 = %d，預期寫入只執行一次", n)
	}
	if n := m.count(t, `SELECT count(*) FROM idempotency.store_requests WHERE request_id = $1`, rid); n != 1 {
		t.Fatalf("冪等紀錄 = %d，預期 1", n)
	}
	changed := proto.Clone(req).(*pb.CreatePostRequest)
	changed.Body = "換了內容"
	_, err = s.client.CreatePost(ctx, connect.NewRequest(changed))
	if connect.CodeOf(err) != connect.CodeInvalidArgument || reasonOf(err) != "IDEMPOTENCY_KEY_REUSED" {
		t.Fatalf("同鍵不同內容 = %v（reason %q），預期 INVALID_ARGUMENT 與 IDEMPOTENCY_KEY_REUSED", err, reasonOf(err))
	}
	got := m.attempts(t, s.id, rid)
	if got["SUCCEEDED:"] != 1 || got["REPLAYED:"] != 1 || got["FAILED:IDEMPOTENCY_KEY_REUSED"] != 1 || len(got) != 3 {
		t.Fatalf("稽核 = %v，預期執行一列 SUCCEEDED、重播一列 REPLAYED、一列 KEY_REUSED", got)
	}
	if n := m.count(t, `SELECT count(*) FROM social.posts WHERE store_id = $1`, store); n != 1 {
		t.Fatalf("KEY_REUSED 後貼文數 = %d，預期仍是 1", n)
	}
}

func TestDelegatedCreateWithPublishAuditsBothActionsOnceAndAReplayAddsNone(t *testing.T) {
	m := startMonolith(t)
	ctx := t.Context()
	store := m.delegatedStore(t)
	s := m.delegatePostsWith(t, "post-create-publish", store, delegation.CapabilityPostsRead, delegation.CapabilityPostsWrite, delegation.CapabilityPostsPublish)

	rid := uuid.NewV4().String()
	req := &pb.CreatePostRequest{RequestId: rid, Body: "代行建立並發布 " + rid, ImageStagedToken: m.uploads.Public(t, s.by, image()).Token, Release: &pb.CreatePostRequest_PublishNow{PublishNow: &pb.PublishNow{}}}
	first, err := s.client.CreatePost(ctx, connect.NewRequest(req))
	if err != nil {
		t.Fatal(err)
	}
	if first.Msg.GetPost().GetStatus() != pb.PostStatus_POST_STATUS_PUBLISHED {
		t.Fatalf("post = %v，預期已發布", first.Msg.GetPost())
	}
	rows := func() map[string]int {
		r, err := m.db.Pool().Query(ctx, `SELECT action || ':' || capability || ':' || result FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND request_id = $2`, s.id, rid)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		got := map[string]int{}
		for r.Next() {
			var k string
			if err := r.Scan(&k); err != nil {
				t.Fatal(err)
			}
			got[k]++
		}
		return got
	}
	if got := rows(); got["POST_CREATE:POSTS_WRITE:SUCCEEDED"] != 1 || got["POST_PUBLISH:POSTS_PUBLISH:SUCCEEDED"] != 1 || len(got) != 2 {
		t.Fatalf("稽核 = %v，預期建立與發布各一列 SUCCEEDED", got)
	}
	again, err := s.client.CreatePost(ctx, connect.NewRequest(req))
	if err != nil || !proto.Equal(again.Msg, first.Msg) {
		t.Fatalf("同鍵重送 = %v，預期第一次的回應", err)
	}
	succeeded := 0
	for k, n := range rows() {
		if strings.HasSuffix(k, ":SUCCEEDED") {
			succeeded += n
		}
	}
	if succeeded != 2 {
		t.Fatalf("重送後 SUCCEEDED 列 %d，預期仍是 2", succeeded)
	}
	if n := m.count(t, `SELECT count(*) FROM social.posts WHERE store_id = $1`, store); n != 1 {
		t.Fatalf("貼文數 = %d，預期 1", n)
	}
}

func TestDelegatedCreateWithAPublishTimeReplaysToOnePostAndOneSchedule(t *testing.T) {
	m := startMonolith(t)
	ctx := t.Context()
	store := m.delegatedStore(t)
	s := m.delegatePostsWith(t, "post-create-scheduled", store, delegation.CapabilityPostsRead, delegation.CapabilityPostsWrite, delegation.CapabilityPostsPublish)

	rid := uuid.NewV4().String()
	at := timestamppb.New(time.Now().Add(24 * time.Hour).Truncate(time.Second))
	req := &pb.CreatePostRequest{RequestId: rid, Body: "代行建立並排程 " + rid, ImageStagedToken: m.uploads.Public(t, s.by, image()).Token, Release: &pb.CreatePostRequest_PublishTime{PublishTime: at}}
	first, err := s.client.CreatePost(ctx, connect.NewRequest(req))
	if err != nil {
		t.Fatal(err)
	}
	post := first.Msg.GetPost()
	if post.GetStatus() != pb.PostStatus_POST_STATUS_DRAFT || post.GetPendingSchedule().GetScheduledBy() != pb.ScheduleKind_SCHEDULE_KIND_DELEGATION || !post.GetPendingSchedule().GetPublishTime().AsTime().Equal(at.AsTime()) {
		t.Fatalf("post = %v", post)
	}
	again, err := s.client.CreatePost(ctx, connect.NewRequest(req))
	if err != nil || !proto.Equal(again.Msg, first.Msg) {
		t.Fatalf("同鍵重送 = %v，預期第一次的回應", err)
	}
	if n := m.count(t, `SELECT count(*) FROM social.posts WHERE store_id = $1`, store); n != 1 {
		t.Fatalf("貼文數 = %d", n)
	}
	if n := m.count(t, `SELECT count(*) FROM social.post_schedules ps JOIN social.posts p ON p.id = ps.post_id WHERE p.store_id = $1`, store); n != 1 {
		t.Fatalf("排程數 = %d", n)
	}
	if n := m.count(t, `SELECT count(*) FROM river.river_job WHERE kind = 'delegation.publish_scheduled' AND args->>'schedule_id' IN (SELECT ps.id::text FROM social.post_schedules ps JOIN social.posts p ON p.id = ps.post_id WHERE p.store_id = $1)`, store); n != 1 {
		t.Fatalf("重送不能多排工作：%d", n)
	}
	if n := m.count(t, `SELECT count(*) FROM river.river_job WHERE kind IN ('delegation.publish_scheduled', 'social.publish_scheduled')`); n != 1 {
		t.Fatalf("代行排程恰好一個工作、social 不排：%d", n)
	}
	if n := m.count(t, `SELECT count(*) FROM delegation.admin_operation_audit_logs WHERE session_id = $1 AND request_id = $2 AND result = 'SUCCEEDED' AND action IN ('POST_CREATE', 'POST_SCHEDULE')`, s.id, rid); n != 2 {
		t.Fatalf("SUCCEEDED 稽核列 %d", n)
	}
}
