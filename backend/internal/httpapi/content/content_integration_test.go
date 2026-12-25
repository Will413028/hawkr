//go:build integration

package content_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/content/v1alpha1"
	adminconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/content/v1alpha1/contentv1alpha1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	contentpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/content/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/content/v1alpha1/contentv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	catalogmod "github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/content"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type fakeMedia struct{}

func (f *fakeMedia) Confirm(_ context.Context, _ media.Uploader, token string, _ media.Visibility) (media.ConfirmedAsset, error) {
	if strings.HasPrefix(token, "gone") {
		return media.ConfirmedAsset{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "image expired")
	}
	return media.ConfirmedAsset{ID: uuid.NewV7(), ObjectKey: "public/" + token + ".jpg", Visibility: media.VisibilityPublic}, nil
}

func (f *fakeMedia) MarkDeleted(context.Context, []uuid.UUID) error { return nil }

type fixture struct {
	url        string
	public     contentv1alpha1connect.ContentPublicServiceClient
	admin      adminconnect.ContentAdminServiceClient
	adminToken string
	buyerToken string
}

func setup(t *testing.T) *fixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: "content", Dir: content.Migrations()},
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "delegation", Dir: delegation.Migrations()},
	))
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	m := content.NewWithPorts(content.Ports{DB: d, Social: noPosts{}, Products: publicProducts{}, Media: &fakeMedia{}, NewID: uuid.NewV7, Now: time.Now, Logger: log})
	dev, err := identity.NewDevAuth(nil)
	if err != nil {
		t.Fatal(err)
	}
	id := identity.New(identity.Deps{
		DB: d, Events: events.NewBus(), Now: time.Now, Logger: log,
		Providers: identity.Providers{Admin: dev.Admins()},
	})
	admin, err := dev.AdminToken("dev_ops")
	if err != nil {
		t.Fatal(err)
	}
	characterize.GrantAdminOwner(t, id, admin)
	_, buyerSession, err := id.DevNewSession(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	images, err := rpc.NewImages(mediaOrigin)
	if err != nil {
		t.Fatal(err)
	}
	h, err := httpapi.NewHandler(httpapi.Deps{Idempotency: &idempotency.Store{}, Procurement: &procurement.Module{}, Catalog: &catalogmod.Module{}, ImageAI: &imageai.Module{}, Buyer: &buyer.Module{}, Social: &social.Module{}, Ready: d.Ping, Content: m, Identity: id, Deletion: &offboarding.Module{}, Seller: &seller.Module{}, Stats: characterize.Stats(t), WebOrigin: characterize.WebOrigin(t), ClosingOrders: struct{ httpseller.ClosingOrders }{}, DashboardOrders: noDashboardOrders{}, Discovery: &discovery.Module{}, ReviewQueue: &reviewqueue.Module{}, Review: &review.Module{}, Assistant: &assistant.Module{}, CRM: &crm.Module{}, Coupon: &coupon.Module{}, Cart: &cart.Module{}, Ordering: &ordering.Module{}, IM: &im.Module{}, BizCalendar: &bizcalendar.Store{}, Payment: &payment.Module{}, Moderation: &moderation.Module{}, Notification: &notification.Module{}, Delegation: delegation.New(delegation.Deps{StoreAccounts: partyfixture.DB(d).Stores, Events: events.NewBus(), NewID: uuid.NewV7, DB: d, Identity: id, Seller: &seller.Module{}, Social: &social.Module{}, Now: time.Now, Logger: log}), Images: images, Logger: log})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &fixture{
		url:        srv.URL,
		public:     contentv1alpha1connect.NewContentPublicServiceClient(srv.Client(), srv.URL, connect.WithProtoJSON(), connect.WithHTTPGet()),
		admin:      adminClient(srv.URL, admin),
		adminToken: admin,
		buyerToken: buyerSession,
	}
}

func adminClient(base, token string) adminconnect.ContentAdminServiceClient {
	session := connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			if token != "" {
				req.Header().Set("Authorization", "Bearer "+token)
			}
			return next(ctx, req)
		}
	})
	return adminconnect.NewContentAdminServiceClient(http.DefaultClient, base,
		connect.WithProtoJSON(), connect.WithHTTPGet(), connect.WithInterceptors(session))
}

const mediaOrigin = "https://media.example.test"

type errorDetails struct {
	localized string
	fields    []string
	sentences []string
}

func wantError(t *testing.T, err error, code connect.Code, reason string) errorDetails {
	t.Helper()
	var ce *connect.Error
	if !errors.As(err, &ce) || ce.Code() != code {
		t.Fatalf("err = %v，預期 %v", err, code)
	}
	got := ""
	var out errorDetails
	for _, d := range ce.Details() {
		v, derr := d.Value()
		if derr != nil {
			t.Fatal(derr)
		}
		switch m := v.(type) {
		case *errdetails.ErrorInfo:
			got = m.GetReason()
		case *errdetails.LocalizedMessage:
			out.localized = m.GetMessage()
		case *errdetails.BadRequest:
			for _, f := range m.GetFieldViolations() {
				out.fields = append(out.fields, f.GetField())
				out.sentences = append(out.sentences, f.GetLocalizedMessage().GetMessage())
			}
		}
	}
	if got != reason {
		t.Fatalf("業務原因 = %q，預期 %q", got, reason)
	}
	return out
}

func TestErrorsCarryUserTextAndFieldPaths(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()

	noTitle := newBanner()
	noTitle.Title = " "
	_, err := f.admin.CreateBanner(ctx, connect.NewRequest(&adminpb.CreateBannerRequest{Banner: noTitle}))
	d := wantError(t, err, connect.CodeInvalidArgument, "")
	if d.localized != "標題必填" || strings.Join(d.fields, ",") != "banner.title" {
		t.Fatalf("標題空白：文字 %q、欄位 %v", d.localized, d.fields)
	}

	noImages := newBanner()
	noImages.PreviewImageStagedToken, noImages.PopupImageStagedToken = "", ""
	_, err = f.admin.CreateBanner(ctx, connect.NewRequest(&adminpb.CreateBannerRequest{Banner: noImages}))
	d = wantError(t, err, connect.CodeInvalidArgument, "")
	if strings.Join(d.fields, ",") != "banner.preview_image_staged_token,banner.popup_image_staged_token" {
		t.Fatalf("沒有圖：欄位 %v", d.fields)
	}

	_, err = f.public.CheckAppVersion(ctx, connect.NewRequest(&contentpb.CheckAppVersionRequest{
		ClientVersion: "1.0.0"}))
	d = wantError(t, err, connect.CodeInvalidArgument, "")
	if strings.Join(d.fields, ",") != "app_type" {
		t.Fatalf("沒帶 App 類型：欄位 %v", d.fields)
	}

	_, err = adminClient(f.url, "").ListBanners(ctx, connect.NewRequest(&adminpb.ListBannersRequest{}))
	if d = wantError(t, err, connect.CodeUnauthenticated, ""); d.localized != "未登入" {
		t.Fatalf("未登入的文字 = %q", d.localized)
	}

	_, err = f.admin.UpdateBanner(ctx, connect.NewRequest(&adminpb.UpdateBannerRequest{Banner: &adminpb.Banner{Id: "0199a1c2-0000-7000-8000-000000000000"}}))
	if d = wantError(t, err, connect.CodeInvalidArgument, ""); d.localized != "" {
		t.Fatalf("沒帶 etag 是 client 的錯，不該有給使用者的文字：%q", d.localized)
	}
}

func TestEveryModuleFieldMapsToARequestPath(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	banner := func(mutate func(*adminpb.Banner)) error {
		b := newBanner()
		mutate(b)
		_, err := f.admin.CreateBanner(ctx, connect.NewRequest(&adminpb.CreateBannerRequest{Banner: b}))
		return err
	}
	gate := func(mutate func(*adminpb.AppVersionGate)) error {
		g := &adminpb.AppVersionGate{AppType: contentpb.AppType_APP_TYPE_SELLER,
			MinimumVersion: "1.2.0", StoreUrl: "itms-apps://apps.apple.com/app/id1"}
		mutate(g)
		_, err := f.admin.CreateAppVersionGate(ctx, connect.NewRequest(&adminpb.CreateAppVersionGateRequest{AppVersionGate: g}))
		return err
	}
	check := func(mutate func(*contentpb.CheckAppVersionRequest)) error {
		req := &contentpb.CheckAppVersionRequest{AppType: contentpb.AppType_APP_TYPE_BUYER, ClientVersion: "1.0.0"}
		mutate(req)
		_, err := f.public.CheckAppVersion(ctx, connect.NewRequest(req))
		return err
	}
	cases := []struct {
		name      string
		err       error
		want      string
		developer bool
	}{
		{"banner 標題", banner(func(b *adminpb.Banner) { b.Title = "" }), "banner.title", false},
		{"banner 按鈕文字", banner(func(b *adminpb.Banner) { b.ButtonText = "一二三四五六七八九十一二三" }), "banner.button_text", false},
		{"banner 結束時間", banner(func(b *adminpb.Banner) {
			b.StartTime, b.EndTime = timestamppb.New(time.Now()), timestamppb.New(time.Now().Add(-time.Hour))
		}), "banner.end_time", false},
		{"banner 沒有點擊行為", banner(func(b *adminpb.Banner) { b.Action = nil }), "banner.action", false},
		{"banner 行為的網址", banner(func(b *adminpb.Banner) {
			b.Action = &contentpb.BannerAction{Kind: &contentpb.BannerAction_Url{Url: "ftp://x"}}
		}), "banner.action.url", false},
		{"banner 行為的商品", banner(func(b *adminpb.Banner) {
			b.Action = &contentpb.BannerAction{Kind: &contentpb.BannerAction_ProductId{}}
		}), "banner.action.product_id", false},
		{"banner 行為的貼文", banner(func(b *adminpb.Banner) {
			b.Action = &contentpb.BannerAction{Kind: &contentpb.BannerAction_PostId{}}
		}), "banner.action.post_id", false},
		{"門檻的 App 類型", gate(func(g *adminpb.AppVersionGate) { g.AppType = 0 }), "app_version_gate.app_type", false},
		{"最低版本", gate(func(g *adminpb.AppVersionGate) { g.MinimumVersion = "1.2" }), "app_version_gate.minimum_version", false},
		{"商店網址", gate(func(g *adminpb.AppVersionGate) { g.StoreUrl = "javascript:alert(1)" }), "app_version_gate.store_url", false},
		{"檢查版本的 App 版本", check(func(r *contentpb.CheckAppVersionRequest) { r.ClientVersion = "" }), "client_version", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := wantError(t, c.err, connect.CodeInvalidArgument, "")
			if strings.Join(d.fields, ",") != c.want || (d.localized == "") != c.developer {
				t.Fatalf("欄位 %v、文字 %q，預期 %s、只給開發者 %v", d.fields, d.localized, c.want, c.developer)
			}
			if d.sentences[0] == "" || (d.sentences[0] == "參數錯誤") != c.developer {
				t.Fatalf("欄位的文字 = %q，只給開發者 %v", d.sentences[0], c.developer)
			}
		})
	}
}

func TestRequiredFieldsAreEnforced(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	cases := []struct {
		valid func() proto.Message
		call  func(proto.Message) error
	}{
		{func() proto.Message { return &adminpb.CreateBannerRequest{Banner: newBanner()} },
			func(m proto.Message) error {
				_, err := f.admin.CreateBanner(ctx, connect.NewRequest(m.(*adminpb.CreateBannerRequest)))
				return err
			}},
		{func() proto.Message {
			return &adminpb.CreateAppVersionGateRequest{AppVersionGate: &adminpb.AppVersionGate{AppType: contentpb.AppType_APP_TYPE_SELLER, MinimumVersion: "1.2.0"}}
		}, func(m proto.Message) error {
			_, err := f.admin.CreateAppVersionGate(ctx, connect.NewRequest(m.(*adminpb.CreateAppVersionGateRequest)))
			return err
		}},
		{func() proto.Message {
			return &contentpb.CheckAppVersionRequest{AppType: contentpb.AppType_APP_TYPE_BUYER, ClientVersion: "1.0.0"}
		}, func(m proto.Message) error {
			_, err := f.public.CheckAppVersion(ctx, connect.NewRequest(m.(*contentpb.CheckAppVersionRequest)))
			return err
		}},
	}
	checked := 0
	for _, c := range cases {
		desc := c.valid().ProtoReflect().Descriptor()
		for _, path := range requiredPaths(desc) {
			want := joinNames(path)
			t.Run(string(desc.Name())+"."+want, func(t *testing.T) {
				m := c.valid()
				clearPath(m.ProtoReflect(), path)
				d := wantError(t, c.call(m), connect.CodeInvalidArgument, "")
				if strings.Join(d.fields, ",") != want {
					t.Fatalf("欄位 %v，預期 %s", d.fields, want)
				}
			})
			checked++
		}
	}
	if checked < 6 {
		t.Fatalf("只找到 %d 個 REQUIRED 欄位，descriptor 的讀取可能失效", checked)
	}
}

func requiredPaths(desc protoreflect.MessageDescriptor) [][]protoreflect.Name {
	var out [][]protoreflect.Name
	fields := desc.Fields()
	for i := range fields.Len() {
		fd := fields.Get(i)
		if !rpc.HasBehavior(fd, annotations.FieldBehavior_REQUIRED) {
			continue
		}
		if fd.Kind() == protoreflect.MessageKind && !fd.IsList() && !fd.IsMap() {
			if sub := requiredPaths(fd.Message()); len(sub) > 0 {
				for _, p := range sub {
					out = append(out, append([]protoreflect.Name{fd.Name()}, p...))
				}
				continue
			}
		}
		out = append(out, []protoreflect.Name{fd.Name()})
	}
	return out
}

func joinNames(path []protoreflect.Name) string {
	parts := make([]string, len(path))
	for i, n := range path {
		parts[i] = string(n)
	}
	return strings.Join(parts, ".")
}

func clearPath(m protoreflect.Message, path []protoreflect.Name) {
	for _, name := range path[:len(path)-1] {
		m = m.Mutable(m.Descriptor().Fields().ByName(name)).Message()
	}
	m.Clear(m.Descriptor().Fields().ByName(path[len(path)-1]))
}

func wantImage(t *testing.T, img *commonpb.Image, suffix string) {
	t.Helper()
	tpl := img.GetUriTemplate()
	if !strings.HasPrefix(tpl, mediaOrigin+"/i/{preset}/") || !strings.HasSuffix(tpl, suffix) || strings.Count(tpl, "{") != 1 {
		t.Fatalf("uri_template = %q，預期 %s/i/{preset}/…%s", tpl, mediaOrigin, suffix)
	}
}

func newBanner() *adminpb.Banner {
	return &adminpb.Banner{
		Title:                   "中秋禮盒",
		ButtonText:              "看看",
		PreviewImageStagedToken: "p1",
		PopupImageStagedToken:   "q1",
		CanvasJson:              `{"objects":[]}`,
		Action:                  &contentpb.BannerAction{Kind: &contentpb.BannerAction_ProductId{ProductId: bannerProduct.String()}},
		DisplayOrder:            1,
		Active:                  true,
	}
}

func mask(paths ...string) *fieldmaskpb.FieldMask { return &fieldmaskpb.FieldMask{Paths: paths} }

func TestAdminServiceRequiresAnAdmin(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	for name, c := range map[string]struct {
		client adminconnect.ContentAdminServiceClient
		code   connect.Code
		reason string
	}{
		"沒有身分": {adminClient(f.url, ""), connect.CodeUnauthenticated, ""},
		"買家":   {adminClient(f.url, f.buyerToken), connect.CodePermissionDenied, ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := c.client.ListBanners(ctx, connect.NewRequest(&adminpb.ListBannersRequest{}))
			wantError(t, err, c.code, c.reason)
		})
	}
}

func TestBannerLifecycle(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	created, err := f.admin.CreateBanner(ctx, connect.NewRequest(&adminpb.CreateBannerRequest{Banner: newBanner()}))
	if err != nil {
		t.Fatal(err)
	}
	b := created.Msg.GetBanner()
	if b.GetEtag() != "1" || b.GetPreviewImageStagedToken() != "" || b.GetCreateTime() == nil {
		t.Fatalf("建立 = %v", b)
	}
	wantImage(t, b.GetPreviewImage(), "/p1.jpg")
	wantImage(t, b.GetPopupImage(), "/q1.jpg")

	live, err := f.public.ListLiveBanners(ctx, connect.NewRequest(&contentpb.ListLiveBannersRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(live.Msg.GetBanners()) != 1 || live.Msg.GetBanners()[0].GetAction().GetProductId() != bannerProduct.String() {
		t.Fatalf("前台 = %v", live.Msg)
	}

	off, err := f.admin.UpdateBanner(ctx, connect.NewRequest(&adminpb.UpdateBannerRequest{
		Banner:     &adminpb.Banner{Id: b.GetId(), Etag: b.GetEtag(), Active: false},
		UpdateMask: mask("active"),
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got := off.Msg.GetBanner(); got.GetActive() || got.GetTitle() != "中秋禮盒" || got.GetEtag() != "2" || got.GetCanvasJson() != `{"objects":[]}` {
		t.Fatalf("停用後 = %v", got)
	}
	live, err = f.public.ListLiveBanners(ctx, connect.NewRequest(&contentpb.ListLiveBannersRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(live.Msg.GetBanners()) != 0 {
		t.Fatalf("停用的 banner 還在前台：%v", live.Msg)
	}

	_, err = f.admin.UpdateBanner(ctx, connect.NewRequest(&adminpb.UpdateBannerRequest{
		Banner: &adminpb.Banner{Id: b.GetId(), Etag: b.GetEtag(), Title: "晚了一步"}, UpdateMask: mask("title"),
	}))
	wantError(t, err, connect.CodeAborted, "VERSION_CONFLICT")
	_, err = f.admin.UpdateBanner(ctx, connect.NewRequest(&adminpb.UpdateBannerRequest{
		Banner: &adminpb.Banner{Id: b.GetId(), Title: "沒帶 etag"}, UpdateMask: mask("title"),
	}))
	wantError(t, err, connect.CodeInvalidArgument, "")

	swapped, err := f.admin.UpdateBanner(ctx, connect.NewRequest(&adminpb.UpdateBannerRequest{
		Banner:     &adminpb.Banner{Id: b.GetId(), Etag: "2", PreviewImageStagedToken: "p2"},
		UpdateMask: mask("preview_image_staged_token"),
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got := swapped.Msg.GetBanner(); !strings.HasSuffix(got.GetPreviewImage().GetUriTemplate(), "/p2.jpg") || got.GetPopupImage().GetUriTemplate() != b.GetPopupImage().GetUriTemplate() {
		t.Fatalf("換圖後 = %v", got)
	}

	_, err = f.admin.DeleteBanner(ctx, connect.NewRequest(&adminpb.DeleteBannerRequest{Id: b.GetId(), Etag: "2"}))
	wantError(t, err, connect.CodeAborted, "VERSION_CONFLICT")
	if _, err := f.admin.DeleteBanner(ctx, connect.NewRequest(&adminpb.DeleteBannerRequest{Id: b.GetId(), Etag: "3"})); err != nil {
		t.Fatal(err)
	}
	_, err = f.admin.GetBanner(ctx, connect.NewRequest(&adminpb.GetBannerRequest{Id: b.GetId()}))
	wantError(t, err, connect.CodeNotFound, "")
	_, err = f.admin.GetBanner(ctx, connect.NewRequest(&adminpb.GetBannerRequest{Id: "42"}))
	wantError(t, err, connect.CodeInvalidArgument, "")

	_, err = f.admin.CreateBanner(ctx, connect.NewRequest(&adminpb.CreateBannerRequest{Banner: &adminpb.Banner{
		Title: "沒有點擊行為", PreviewImageStagedToken: "p", PopupImageStagedToken: "q",
	}}))
	wantError(t, err, connect.CodeInvalidArgument, "")
}

func TestAppVersionGates(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	gate := &adminpb.AppVersionGate{AppType: contentpb.AppType_APP_TYPE_BUYER, MinimumVersion: "1.2.0", StoreUrl: "itms-apps://apps.apple.com/app/id1"}
	created, err := f.admin.CreateAppVersionGate(ctx, connect.NewRequest(&adminpb.CreateAppVersionGateRequest{AppVersionGate: gate}))
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.admin.CreateAppVersionGate(ctx, connect.NewRequest(&adminpb.CreateAppVersionGateRequest{AppVersionGate: gate}))
	wantError(t, err, connect.CodeAlreadyExists, "VERSION_CONFLICT")

	updated, err := f.admin.UpdateAppVersionGate(ctx, connect.NewRequest(&adminpb.UpdateAppVersionGateRequest{
		AppVersionGate: &adminpb.AppVersionGate{AppType: contentpb.AppType_APP_TYPE_BUYER, MinimumVersion: "1.3.0", Etag: created.Msg.GetAppVersionGate().GetEtag()},
		UpdateMask:     mask("minimum_version"),
	}))
	if err != nil {
		t.Fatal(err)
	}
	if g := updated.Msg.GetAppVersionGate(); g.GetMinimumVersion() != "1.3.0" || g.GetStoreUrl() == "" || g.GetEtag() != "2" {
		t.Fatalf("修改後 = %v", g)
	}
	check, err := f.public.CheckAppVersion(ctx, connect.NewRequest(&contentpb.CheckAppVersionRequest{AppType: contentpb.AppType_APP_TYPE_BUYER, ClientVersion: "1.2.9"}))
	if err != nil {
		t.Fatal(err)
	}
	if !check.Msg.GetUpdateRequired() || check.Msg.GetMinimumVersion() != "1.3.0" {
		t.Fatalf("版本檢查 = %v", check.Msg)
	}
	list, err := f.admin.ListAppVersionGates(ctx, connect.NewRequest(&adminpb.ListAppVersionGatesRequest{}))
	if err != nil || len(list.Msg.GetAppVersionGates()) != 1 {
		t.Fatalf("清單 = %v, %v", list, err)
	}
}

func TestHTTPCaching(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	type responseMeta struct {
		StatusCode int
		Header     http.Header
	}
	get := func(procedure, ifNoneMatch string, admin bool) responseMeta {
		t.Helper()
		u := f.url + procedure + "?" + url.Values{"connect": {"v1"}, "encoding": {"json"}, "message": {"{}"}}.Encode()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, u, nil)
		if err != nil {
			t.Fatal(err)
		}
		if ifNoneMatch != "" {
			req.Header.Set("If-None-Match", ifNoneMatch)
		}
		if admin {
			req.Header.Set("Authorization", "Bearer "+f.adminToken)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if err := resp.Body.Close(); err != nil {
			t.Fatal(err)
		}
		return responseMeta{StatusCode: resp.StatusCode, Header: resp.Header}
	}
	const live = contentv1alpha1connect.ContentPublicServiceListLiveBannersProcedure

	first := get(live, "", false)
	tag := first.Header.Get("ETag")
	if first.StatusCode != http.StatusOK || first.Header.Get("Cache-Control") != "public, no-cache" || !strings.HasPrefix(tag, `W/"`) {
		t.Fatalf("第一次 = %d，Cache-Control %q，ETag %q", first.StatusCode, first.Header.Get("Cache-Control"), tag)
	}
	varyTokens := map[string]int{}
	for _, line := range first.Header.Values("Vary") {
		for _, tok := range strings.Split(line, ",") {
			varyTokens[strings.TrimSpace(tok)]++
		}
	}
	wantVary := map[string]int{"Accept-Language": 1, "Accept-Encoding": 1, "Authorization": 1, "Cookie": 1}
	if !reflect.DeepEqual(varyTokens, wantVary) {
		t.Fatalf("Vary = %q，預期 Accept-Language、Accept-Encoding、Authorization、Cookie 各一個", first.Header.Values("Vary"))
	}
	if again := get(live, tag, false); again.StatusCode != http.StatusNotModified || again.Header.Get("ETag") != tag {
		t.Fatalf("內容沒變 = %d（ETag %q）", again.StatusCode, again.Header.Get("ETag"))
	}
	if _, err := f.admin.CreateBanner(ctx, connect.NewRequest(&adminpb.CreateBannerRequest{Banner: newBanner()})); err != nil {
		t.Fatal(err)
	}
	if changed := get(live, tag, false); changed.StatusCode != http.StatusOK || changed.Header.Get("ETag") == tag {
		t.Fatalf("內容變了 = %d（ETag %q）", changed.StatusCode, changed.Header.Get("ETag"))
	}

	admin := get(adminconnect.ContentAdminServiceListBannersProcedure, "", true)
	if admin.StatusCode != http.StatusOK || admin.Header.Get("Cache-Control") != "private, no-store" || admin.Header.Get("ETag") != "" {
		t.Fatalf("後台 = %d，Cache-Control %q，ETag %q", admin.StatusCode, admin.Header.Get("Cache-Control"), admin.Header.Get("ETag"))
	}
	unauth := get(adminconnect.ContentAdminServiceListBannersProcedure, "", false)
	if unauth.StatusCode != http.StatusUnauthorized || unauth.Header.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("沒有身分 = %d，Cache-Control %q", unauth.StatusCode, unauth.Header.Get("Cache-Control"))
	}
}

func TestTraceIDAndRequestLimit(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	const clientTrace = "4bf92f3577b34da6a3ce929d0e0e4736"
	req := connect.NewRequest(&contentpb.CheckAppVersionRequest{})
	req.Header().Set("traceparent", "00-"+clientTrace+"-00f067aa0ba902b7-01")
	_, err := f.public.CheckAppVersion(ctx, req)
	var ce *connect.Error
	if !errors.As(err, &ce) || len(ce.Meta().Get("X-Trace-Id")) != 32 || ce.Meta().Get("X-Trace-Id") == clientTrace {
		t.Fatalf("錯誤的回應要帶入口自己的 trace id：%v（%q）", err, ce.Meta().Get("X-Trace-Id"))
	}
	resp, err := f.public.ListLiveBanners(ctx, connect.NewRequest(&contentpb.ListLiveBannersRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.Header().Get("X-Trace-Id"); len(got) != 32 {
		t.Fatalf("沒帶 trace id 時自己產生：%q", got)
	}

	big := newBanner()
	big.CanvasJson = strings.Repeat("x", 3<<20)
	_, err = f.admin.CreateBanner(ctx, connect.NewRequest(&adminpb.CreateBannerRequest{Banner: big}))
	if connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("超過 2 MiB 的請求：err = %v", err)
	}
}

type noDashboardOrders struct{}

func (noDashboardOrders) SalesStats(context.Context, int64, []httpseller.SalesWindow) ([]httpseller.SalesStats, error) {
	return nil, errors.New("not used")
}

func (noDashboardOrders) StatusCounts(context.Context, int64) (httpseller.OrderStatusCounts, error) {
	return httpseller.OrderStatusCounts{}, errors.New("not used")
}

var bannerProduct = uuid.MustParse("018f0000-0000-7000-8000-0000000000a1")

type publicProducts struct{}

func (publicProducts) PublicProduct(_ context.Context, id uuid.UUID, _ time.Time) (catalogmod.Product, error) {
	if id != bannerProduct {
		return catalogmod.Product{}, catalogmod.ErrProductNotFound
	}
	return catalogmod.Product{ID: id}, nil
}

type noPosts struct{}

func (noPosts) PubliclyReadablePosts(context.Context, []uuid.UUID) (map[uuid.UUID]bool, error) {
	return map[uuid.UUID]bool{}, nil
}
