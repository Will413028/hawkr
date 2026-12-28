//go:build integration

package characterization

import (
	"context"
	"testing"
	"uuid"

	modsharedpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1alpha1"

	adminmoderationconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1/moderationv1alpha1connect"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminmoderationpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/social/v1alpha1/socialv1alpha1connect"
)

type takedownFixture struct {
	owner      socialv1alpha1connect.SocialAppServiceClient
	public     socialv1alpha1connect.SocialPublicServiceClient
	buyer      socialv1alpha1connect.SocialPublicServiceClient
	governance adminmoderationconnect.ModerationAdminServiceClient
	post       *pb.Post
	storeID    string
}

func bearer(token string) connect.ClientOption {
	return connect.WithInterceptors(connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			req.Header().Set("Authorization", "Bearer "+token)
			return next(ctx, req)
		}
	}))
}

func newTakedownFixture(t *testing.T, m *monolith) *takedownFixture {
	t.Helper()
	ctx := t.Context()
	hc := m.srv.Client()
	ownerToken := m.newCustomer(t, true)
	f := &takedownFixture{
		owner:      socialv1alpha1connect.NewSocialAppServiceClient(hc, m.srv.URL, bearer(ownerToken)),
		public:     socialv1alpha1connect.NewSocialPublicServiceClient(hc, m.srv.URL),
		buyer:      socialv1alpha1connect.NewSocialPublicServiceClient(hc, m.srv.URL, bearer(m.newCustomer(t, false))),
		governance: adminmoderationconnect.NewModerationAdminServiceClient(hc, m.srv.URL, bearer(m.adminToken)),
	}
	res, err := f.owner.CreatePost(ctx, connect.NewRequest(&pb.CreatePostRequest{RequestId: uuid.NewV4().String(), Body: "下架測試 " + uuid.NewV4().String(), ImageStagedToken: m.image(t, ownerToken, image()), Release: &pb.CreatePostRequest_PublishNow{PublishNow: &pb.PublishNow{}}}))
	if err != nil {
		t.Fatal(err)
	}
	f.post = res.Msg.GetPost()
	f.storeID = f.post.GetStore().GetId()
	if f.storeID == "" {
		t.Fatal("建立貼文的回應沒有店家卡片")
	}
	return f
}

func (f *takedownFixture) takedown(t *testing.T) *adminmoderationpb.Measure {
	t.Helper()
	res, err := f.governance.CreateMeasure(t.Context(), connect.NewRequest(&adminmoderationpb.CreateMeasureRequest{
		RequestId: uuid.NewV4().String(), Subject: &adminmoderationpb.CreateMeasureRequest_StoreId{StoreId: f.storeID}, Statement: "內容違規", Note: "內部紀錄",
		Measure: &adminmoderationpb.CreateMeasureRequest_ContentTakedown{ContentTakedown: &adminmoderationpb.ContentTakedownInput{
			Contents: []*modsharedpb.ContentRef{{Kind: commonpb.SubjectKind_SUBJECT_KIND_POST, Id: f.post.GetId()}},
			Violation: &adminmoderationpb.ViolationBasis{Finding: &adminmoderationpb.NewFinding{
				Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM, Severity: modsharedpb.ViolationSeverity_VIOLATION_SEVERITY_LOW,
			}},
		}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	return res.Msg.GetMeasure()
}

func (f *takedownFixture) mine(t *testing.T) *pb.Post {
	t.Helper()
	res, err := f.owner.GetMyPost(t.Context(), connect.NewRequest(&pb.GetMyPostRequest{PostId: f.post.GetId()}))
	if err != nil {
		t.Fatal(err)
	}
	return res.Msg.GetPost()
}

func wantCode(t *testing.T, what string, err error, want connect.Code) {
	t.Helper()
	if connect.CodeOf(err) != want {
		t.Fatalf("%s：err=%v，預期 %v", what, err, want)
	}
}

func TestContentTakedownThroughConnect(t *testing.T) {
	m := startMonolith(t)

	t.Run("public read returns not found", func(t *testing.T) {
		f := newTakedownFixture(t, m)
		if _, err := f.public.GetPost(t.Context(), connect.NewRequest(&pb.GetPostRequest{PostId: f.post.GetId()})); err != nil {
			t.Fatalf("下架前公開讀取要成功：%v", err)
		}
		f.takedown(t)
		_, err := f.public.GetPost(t.Context(), connect.NewRequest(&pb.GetPostRequest{PostId: f.post.GetId()}))
		wantCode(t, "下架後的公開讀取", err, connect.CodeNotFound)
		_, err = f.buyer.GetPost(t.Context(), connect.NewRequest(&pb.GetPostRequest{PostId: f.post.GetId()}))
		wantCode(t, "下架後買家的公開讀取", err, connect.CodeNotFound)
	})

	t.Run("owner update is rejected", func(t *testing.T) {
		f := newTakedownFixture(t, m)
		f.takedown(t)
		mine := f.mine(t)
		_, err := f.owner.UpdatePost(t.Context(), connect.NewRequest(&pb.UpdatePostRequest{
			RequestId:  uuid.NewV4().String(),
			Post:       &pb.Post{Id: mine.GetId(), Etag: mine.GetEtag(), Body: "下架後的編輯"},
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"body"}},
		}))
		wantCode(t, "下架後的編輯", err, connect.CodeFailedPrecondition)
		if got := f.mine(t); got.GetBody() != f.post.GetBody() || got.GetEtag() != mine.GetEtag() {
			t.Fatalf("被拒絕的編輯不能改內容或版本：%+v", got)
		}
	})

	t.Run("owner publish is rejected", func(t *testing.T) {
		f := newTakedownFixture(t, m)
		f.takedown(t)
		mine := f.mine(t)
		_, err := f.owner.PublishPost(t.Context(), connect.NewRequest(&pb.PublishPostRequest{RequestId: uuid.NewV4().String(), PostId: mine.GetId(), Etag: mine.GetEtag()}))
		wantCode(t, "下架後的發布", err, connect.CodeFailedPrecondition)
		un, err := f.owner.UnpublishPost(t.Context(), connect.NewRequest(&pb.UnpublishPostRequest{RequestId: uuid.NewV4().String(), PostId: mine.GetId(), Etag: mine.GetEtag()}))
		if err != nil {
			t.Fatalf("下架後取消發布要照常：%v", err)
		}
		_, err = f.owner.PublishPost(t.Context(), connect.NewRequest(&pb.PublishPostRequest{RequestId: uuid.NewV4().String(), PostId: mine.GetId(), Etag: un.Msg.GetPost().GetEtag()}))
		wantCode(t, "取消發布後再發布", err, connect.CodeFailedPrecondition)
	})

	t.Run("owner read shows the measure id", func(t *testing.T) {
		f := newTakedownFixture(t, m)
		if f.mine(t).TakedownMeasureId != nil {
			t.Fatal("沒被下架的貼文不該帶措施 ID")
		}
		measureID := f.takedown(t).GetId()
		if got := f.mine(t).GetTakedownMeasureId(); got != measureID {
			t.Fatalf("GetMyPost 的措施 ID = %q，預期 %q", got, measureID)
		}
		list, err := f.owner.ListMyPosts(t.Context(), connect.NewRequest(&pb.ListMyPostsRequest{PageSize: 50}))
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, p := range list.Msg.GetPosts() {
			if p.GetId() == f.post.GetId() {
				found = true
				if p.GetTakedownMeasureId() != measureID {
					t.Fatalf("ListMyPosts 的措施 ID = %q，預期 %q", p.GetTakedownMeasureId(), measureID)
				}
			}
		}
		if !found {
			t.Fatal("ListMyPosts 要列出被下架的貼文")
		}
	})

	t.Run("public read never shows the measure id", func(t *testing.T) {
		f := newTakedownFixture(t, m)
		for name, c := range map[string]socialv1alpha1connect.SocialPublicServiceClient{"visitor": f.public, "buyer": f.buyer} {
			res, err := c.GetPost(t.Context(), connect.NewRequest(&pb.GetPostRequest{PostId: f.post.GetId()}))
			if err != nil || res.Msg.GetPost().TakedownMeasureId != nil {
				t.Fatalf("%s 下架前：err=%v post=%+v", name, err, res.Msg.GetPost())
			}
		}
		measure := f.takedown(t)
		if _, err := f.governance.RevokeMeasure(t.Context(), connect.NewRequest(&adminmoderationpb.RevokeMeasureRequest{
			Id: measure.GetId(), Reason: adminmoderationpb.AdminRevokeReason_ADMIN_REVOKE_REASON_ADMIN_CORRECTION, Etag: measure.GetEtag(),
		})); err != nil {
			t.Fatal(err)
		}
		for name, c := range map[string]socialv1alpha1connect.SocialPublicServiceClient{"visitor": f.public, "buyer": f.buyer} {
			res, err := c.GetPost(t.Context(), connect.NewRequest(&pb.GetPostRequest{PostId: f.post.GetId()}))
			if err != nil || res.Msg.GetPost().TakedownMeasureId != nil {
				t.Fatalf("%s 撤銷後：err=%v post=%+v", name, err, res.Msg.GetPost())
			}
		}
		if f.mine(t).TakedownMeasureId != nil {
			t.Fatal("撤銷之後店主讀到的貼文不該再帶措施 ID")
		}
	})

	t.Run("unpublish and delete still work", func(t *testing.T) {
		f := newTakedownFixture(t, m)
		f.takedown(t)
		mine := f.mine(t)
		if _, err := f.owner.UnpublishPost(t.Context(), connect.NewRequest(&pb.UnpublishPostRequest{RequestId: uuid.NewV4().String(), PostId: mine.GetId(), Etag: mine.GetEtag()})); err != nil {
			t.Fatalf("下架後取消發布：%v", err)
		}
		if _, err := f.owner.DeletePost(t.Context(), connect.NewRequest(&pb.DeletePostRequest{RequestId: uuid.NewV4().String(), PostId: mine.GetId()})); err != nil {
			t.Fatalf("下架後刪除：%v", err)
		}
	})
}
