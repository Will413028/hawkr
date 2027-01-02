package rpc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/content/v1"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	contentpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/content/v1"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestAudienceFollowsTheServiceName(t *testing.T) {
	cases := []struct {
		procedure string
		want      Audience
		ok        bool
	}{
		{"/hawkr.content.v1.ContentPublicService/ListLiveBanners", AudiencePublic, true},
		{"/hawkr.content.v1.ContentPublicService/", AudiencePublic, true},
		{"/hawkr.ordering.v1.OrderingAppService/GetOrder", AudienceApp, true},
		{"/hawkr.admin.content.v1.ContentAdminService/UpdateBanner", AudienceAdmin, true},
		{"/hawkr.ordering.v1.OrderingInviteeService/GetOrder", 0, false},
		{"/hawkr.content.v1.ContentAdminService/UpdateBanner", 0, false},
		{"/hawkr.admin.content.v1.ContentPublicService/ListLiveBanners", 0, false},
		{"/hawkr.content.v1.ContentService/GetBanner", 0, false},
	}
	for _, c := range cases {
		got, ok := AudienceOf(c.procedure)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("AudienceOf(%q) = %v, %v", c.procedure, got, ok)
		}
	}
}

func TestAuthorizeChecksTheCallerAgainstTheAudience(t *testing.T) {
	const (
		public = "/hawkr.content.v1.ContentPublicService/ListLiveBanners"
		app    = "/hawkr.ordering.v1.OrderingAppService/GetOrder"
		admin  = "/hawkr.admin.content.v1.ContentAdminService/GetBanner"
	)
	buyer := &identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(7)}
	staff := &identity.Principal{Kind: identity.PrincipalAdmin, AdminID: ids.From[ids.AdminID](idfixture.Account(7).UUID())}
	cases := []struct {
		name      string
		procedure string
		caller    *identity.Principal
		want      connect.Code
	}{
		{"public 不需要身分", public, nil, 0},
		{"public 帶了身分也通過", public, buyer, 0},
		{"admin 沒有身分", admin, nil, connect.CodeUnauthenticated},
		{"admin 是買家", admin, buyer, connect.CodePermissionDenied},
		{"admin 是管理員", admin, staff, 0},
		{"app 沒有身分", app, nil, connect.CodeUnauthenticated},
		{"app 是帳號", app, buyer, 0},
		{"app 是同號的管理員", app, staff, connect.CodePermissionDenied},
		{"不符合命名規則", "/hawkr.content.v1.ContentService/GetBanner", staff, connect.CodePermissionDenied},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			if c.caller != nil {
				ctx = WithPrincipal(ctx, *c.caller)
			}
			err := authorize(ctx, c.procedure)
			if c.want == 0 && err != nil {
				t.Fatalf("err = %v", err)
			}
			if c.want != 0 && codeOf(err) != c.want {
				t.Fatalf("err = %v，預期 %v", err, c.want)
			}
		})
	}
}

func TestADelegationHeaderIsAcceptedOnlyFromAnAdminOnADelegableMethod(t *testing.T) {
	const (
		delegable = "/hawkr.ordering.v1.OrderingAppService/GetSellerOrder"
		other     = "/hawkr.ordering.v1.OrderingAppService/GetOrder"
	)
	owner := &identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(7)}
	staff := &identity.Principal{Kind: identity.PrincipalAdmin, AdminID: ids.From[ids.AdminID](idfixture.Account(7).UUID())}
	i := &interceptor{log: slog.New(slog.DiscardHandler), delegable: NewDelegable(delegable)}
	header := http.Header{}
	header.Set(DelegationSessionHeader, "1")
	cases := []struct {
		name      string
		procedure string
		caller    *identity.Principal
		want      connect.Code
	}{
		{"沒有身分", delegable, nil, connect.CodeUnauthenticated},
		{"店主帳號帶代行標頭", delegable, owner, connect.CodePermissionDenied},
		{"管理員呼叫可代行的方法", delegable, staff, 0},
		{"管理員呼叫不可代行的方法", other, staff, connect.CodePermissionDenied},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			if c.caller != nil {
				ctx = WithPrincipal(ctx, *c.caller)
			}
			err := i.authorize(ctx, c.procedure, header)
			if c.want == 0 && err != nil {
				t.Fatalf("err = %v", err)
			}
			if c.want != 0 && codeOf(err) != c.want {
				t.Fatalf("err = %v，預期 %v", err, c.want)
			}
		})
	}
}

func detailsOf(t *testing.T, err *connect.Error) (reason, localized string, fields []string) {
	t.Helper()
	for _, d := range err.Details() {
		v, derr := d.Value()
		if derr != nil {
			t.Fatal(derr)
		}
		switch m := v.(type) {
		case *errdetails.ErrorInfo:
			if m.GetDomain() != "hawkr" {
				t.Fatalf("ErrorInfo 的 domain = %q", m.GetDomain())
			}
			reason = m.GetReason()
		case *errdetails.LocalizedMessage:
			if m.GetLocale() != "zh-TW" {
				t.Fatalf("LocalizedMessage 的 locale = %q", m.GetLocale())
			}
			localized = m.GetMessage()
		case *errdetails.BadRequest:
			for _, f := range m.GetFieldViolations() {
				if f.GetLocalizedMessage().GetMessage() == "" {
					t.Fatalf("欄位 %s 沒有給使用者的文字", f.GetField())
				}
				fields = append(fields, f.GetField())
			}
		}
	}
	return reason, localized, fields
}

func TestToConnectMapsErrors(t *testing.T) {
	downstream := connect.NewError(connect.CodeUnauthenticated, errors.New("media-service：token 無效"))
	cases := []struct {
		name      string
		err       error
		code      connect.Code
		reason    string
		localized string
		internal  bool
	}{
		{"InvalidInput", apperr.ForUser(apperr.KindInvalidInput, uitext.TestMessage(uitext.ZhTW, "標題必填")), connect.CodeInvalidArgument, "", "標題必填", false},
		{"包過一層的 NotFound", fmt.Errorf("讀取：%w", apperr.ForUser(apperr.KindNotFound, uitext.TestMessage(uitext.ZhTW, "食譜不存在"))), connect.CodeNotFound, "", "食譜不存在", false},
		{"VersionConflict 帶業務原因", apperr.DeveloperOnly(apperr.KindVersionConflict, "modified"), connect.CodeAborted, "VERSION_CONFLICT", "這筆資料已有較新的版本。請查看最新內容，確認後再送出。", false},
		{"AlreadyExists 帶模組給的原因", apperr.DeveloperOnly(apperr.KindAlreadyExists, "already exists").WithReason(apperr.ReasonVersionConflict),
			connect.CodeAlreadyExists, "VERSION_CONFLICT", "這筆資料已有較新的版本。請查看最新內容，確認後再送出。", false},
		{"AlreadyExists 沒有原因", apperr.ForUser(apperr.KindAlreadyExists, uitext.TestMessage(uitext.ZhTW, "名稱重複")), connect.CodeAlreadyExists, "", "名稱重複", false},
		{"FailedPrecondition", apperr.ForUser(apperr.KindFailedPrecondition, uitext.TestMessage(uitext.ZhTW, "已達上限")), connect.CodeFailedPrecondition, "", "已達上限", false},
		{"Unauthenticated", apperr.ForUser(apperr.KindUnauthenticated, uitext.TestMessage(uitext.ZhTW, "登入已失效")), connect.CodeUnauthenticated, "", "登入已失效", false},
		{"PermissionDenied", apperr.ForUser(apperr.KindPermissionDenied, uitext.TestMessage(uitext.ZhTW, "帳號已停權")), connect.CodePermissionDenied, "", "帳號已停權", false},
		{"Unavailable", apperr.ForUser(apperr.KindUnavailable, uitext.TestMessage(uitext.ZhTW, "此登入方式目前無法使用")), connect.CodeUnavailable, "", "此登入方式目前無法使用", false},
		{"ResourceExhausted", apperr.ForUser(apperr.KindResourceExhausted, uitext.TestMessage(uitext.ZhTW, "今天的次數已用完")), connect.CodeResourceExhausted, "", "今天的次數已用完", false},
		{"沒有分類：訊息固定、不外洩", errors.New("pq: connection refused 10.0.0.3"), connect.CodeInternal, "", "", true},
		{"下游的 Connect 錯誤變成 internal", fmt.Errorf("content：轉正圖片：%w", downstream), connect.CodeInternal, "", "", true},
		{"傳輸層的錯誤：只給開發者看", DeveloperError(connect.CodeInvalidArgument, "id is not a valid ID"), connect.CodeInvalidArgument, "", "", false},
		{"傳輸層的錯誤：給使用者看", userError(connect.CodeUnauthenticated, CommonText(context.Background(), connect.CodeUnauthenticated)), connect.CodeUnauthenticated, "", "未登入", false},
		{"逾時", fmt.Errorf("查詢：%w", context.DeadlineExceeded), connect.CodeDeadlineExceeded, "", "服務暫時不可用", false},
		{"等鎖逾時", fmt.Errorf("寫入：%w", &pgconn.PgError{Code: "55P03", Message: "canceling statement due to lock timeout"}), connect.CodeUnavailable, "", "服務暫時不可用", false},
		{"交易時限", fmt.Errorf("寫入：%w", &pgconn.PgError{Code: "25P04"}), connect.CodeUnavailable, "", "服務暫時不可用", false},
		{"取消", fmt.Errorf("查詢：%w", context.Canceled), connect.CodeCanceled, "", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := toConnect(context.Background(), c.err)
			ce := got.err
			if ce.Code() != c.code || got.internal != c.internal {
				t.Fatalf("= %v（%q, internal %v）", ce.Code(), ce.Message(), got.internal)
			}
			reason, localized, _ := detailsOf(t, ce)
			if reason != c.reason || localized != c.localized {
				t.Fatalf("reason = %q、文字 = %q，預期 %q、%q", reason, localized, c.reason, c.localized)
			}
			if c.internal && ce.Message() != "common.error.INTERNAL" {
				t.Fatalf("internal 的訊息 = %q，內部細節外洩", ce.Message())
			}
		})
	}
	if got := toConnect(context.Background(), nil); got.err != nil {
		t.Fatal("nil 應回 nil")
	}
}

func TestMetadataReachesErrorInfoOnlyWhenSet(t *testing.T) {
	metadata := func(err error) map[string]string {
		t.Helper()
		for _, d := range toConnect(context.Background(), err).err.Details() {
			v, derr := d.Value()
			if derr != nil {
				t.Fatal(derr)
			}
			if info, ok := v.(*errdetails.ErrorInfo); ok {
				return info.GetMetadata()
			}
		}
		t.Fatal("沒有 ErrorInfo")
		return nil
	}
	with := apperr.DeveloperOnly(apperr.KindFailedPrecondition, "prospect match found").WithReason(apperr.ReasonProspectMatchFound).WithMetadata("prospectIds", "3,7")
	if got := metadata(with); len(got) != 1 || got["prospectIds"] != "3,7" {
		t.Fatalf("metadata = %v", got)
	}
	if got := metadata(apperr.DeveloperOnly(apperr.KindVersionConflict, "expired")); len(got) != 0 {
		t.Fatalf("沒有設定 Metadata 的錯誤不應帶 metadata：%v", got)
	}
}

func TestResourceExhaustedCarriesRetryInfo(t *testing.T) {
	ce := toConnect(context.Background(), apperr.DeveloperOnly(apperr.KindResourceExhausted, "retry in 45 seconds").WithRetryAfter(45*time.Second)).err
	var delay time.Duration
	for _, d := range ce.Details() {
		v, err := d.Value()
		if err != nil {
			t.Fatal(err)
		}
		if ri, ok := v.(*errdetails.RetryInfo); ok {
			delay = ri.GetRetryDelay().AsDuration()
		}
	}
	if delay != 45*time.Second {
		t.Fatalf("RetryInfo = %v，預期 45s", delay)
	}
	for _, d := range toConnect(context.Background(), apperr.DeveloperOnly(apperr.KindResourceExhausted, "quota used up")).err.Details() {
		if v, _ := d.Value(); v != nil {
			if _, ok := v.(*errdetails.RetryInfo); ok {
				t.Fatal("不知道何時可以再試時不帶 RetryInfo")
			}
		}
	}
}

func TestFieldPathsMapModuleFields(t *testing.T) {
	paths := FieldPaths{
		"Title":              "banner.title",
		"Ingredients[].Name": "item.ingredients[].name",
		"Tags[]":             "item.tags[]",
		"Steps[].Photos[]":   "item.steps[].photos[]",
	}
	invalid := func() *apperr.Error {
		return apperr.ForUser(apperr.KindInvalidInput, uitext.TestMessage(uitext.ZhTW, "不合法"))
	}
	cases := []struct {
		name     string
		err      error
		want     []string
		unmapped []string
	}{
		{"對應到請求的路徑", WithFieldPaths(invalid().On("Title"), paths), []string{"banner.title"}, nil},
		{"索引依序填入", WithFieldPaths(invalid().On("Ingredients[2].Name"), paths), []string{"item.ingredients[2].name"}, nil},
		{"repeated 欄位的單一元素接上同一個索引", WithFieldPaths(invalid().On("Tags[1]", "Tags"), paths), []string{"item.tags[1]", "item.tags"}, nil},
		{"巢狀 repeated 的元素", WithFieldPaths(invalid().On("Steps[3].Photos[0]"), paths), []string{"item.steps[3].photos[0]"}, nil},
		{"單值欄位被回報成索引：沒有明列 repeated 目標就對應不到", WithFieldPaths(invalid().On("Title[2]"), paths), nil, []string{"Title[2]"}},
		{"元素的欄位沒有對應仍要回報", WithFieldPaths(invalid().On("Servings[2]"), paths), nil, []string{"Servings[2]"}},
		{"包在更外層也找得到", fmt.Errorf("外層：%w", WithFieldPaths(invalid().On("Title"), paths)), []string{"banner.title"}, nil},
		{"沒有對應的欄位要回報", WithFieldPaths(invalid().On("Title", "Servings"), paths), []string{"banner.title"}, []string{"Servings"}},
		{"handler 沒有包：全部回報", invalid().On("Title"), nil, []string{"Title"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := toConnect(context.Background(), c.err)
			_, localized, fields := detailsOf(t, got.err)
			if localized != "不合法" {
				t.Fatalf("文字 = %q，對應不到欄位時也要有", localized)
			}
			if fmt.Sprint(fields) != fmt.Sprint(c.want) || fmt.Sprint(got.unmapped) != fmt.Sprint(c.unmapped) {
				t.Fatalf("欄位 = %v、沒對應到 %v，預期 %v、%v", fields, got.unmapped, c.want, c.unmapped)
			}
		})
	}
	if WithFieldPaths(nil, paths) != nil {
		t.Fatal("nil 應回 nil")
	}
}

func TestOnlyInvalidArgumentCarriesFieldViolations(t *testing.T) {
	paths := FieldPaths{"EndsAt": "end_time"}
	got := toConnect(context.Background(), WithFieldPaths(apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid input").On("EndsAt"), paths))
	_, _, fields := detailsOf(t, got.err)
	if fmt.Sprint(fields) != "[end_time]" || len(got.unmapped) != 0 {
		t.Fatalf("invalid_argument 欄位 = %v、unmapped = %v", fields, got.unmapped)
	}
}

func TestFieldErrorsKeepTheIndexOfRepeatedFields(t *testing.T) {
	_, badID := ParseID("stores[1].store_id", "x")
	_, badUUID := ParseUUID("items[0].tags[2].id", "x")
	_, _, badMoney := ParseMoney(context.Background(), "stores[3].order_amount", nil)
	for want, err := range map[string]error{
		"[stores[1].store_id]":     badID,
		"[items[0].tags[2].id]":    badUUID,
		"[stores[3].order_amount]": badMoney,
		"[stores[0].name]":         UserFieldError("stores[0].name", uitext.TestMessage(uitext.ZhTW, "必填")),
		"[name]":                   UserFieldError("name", uitext.TestMessage(uitext.ZhTW, "必填")),
	} {
		got := toConnect(context.Background(), err)
		if _, _, fields := detailsOf(t, got.err); fmt.Sprint(fields) != want || len(got.unmapped) != 0 {
			t.Errorf("欄位 = %v、unmapped = %v，要 %s", fields, got.unmapped, want)
		}
	}
}

func TestCheckFieldPathsFindsMissingPaths(t *testing.T) {
	desc := (&adminpb.ListBannersResponse{}).ProtoReflect().Descriptor()
	got := CheckFieldPaths(desc, FieldPaths{
		"Title":          "banners[].title",
		"Gone":           "banners[].no_such_field",
		"TooDeep":        "banners[].title.x",
		"Title[]":        "banners[].title[]",
		"Banners":        "banners",
		"Banners[].Bare": "banners.title",
	})
	if fmt.Sprint(got) != "[banners.title banners[].no_such_field banners[].title.x banners[].title[]]" {
		t.Fatalf("CheckFieldPaths = %v", got)
	}
}

func TestReasonsMatchTheContract(t *testing.T) {
	var goNames []string
	for _, r := range apperr.Reasons() {
		goNames = append(goNames, r.String())
		if n, ok := commonpb.ErrorReason_value[r.String()]; !ok || n == 0 {
			t.Errorf("apperr 的 %q 不在 api/ 的 ErrorReason", r)
		}
	}
	for name, n := range commonpb.ErrorReason_value {
		if n != 0 && !slices.Contains(goNames, name) {
			t.Errorf("ErrorReason 的 %s 在 apperr 沒有對應的 Reason", name)
		}
	}
}

func TestEnumsConvertByDroppingThePrefix(t *testing.T) {
	type appType string
	if got := EnumFromProto[appType](contentpb.AppType_APP_TYPE_SELLER); got != "SELLER" {
		t.Fatalf("EnumFromProto = %q", got)
	}
	if got := EnumFromProto[appType](contentpb.AppType_APP_TYPE_UNSPECIFIED); got != "" {
		t.Fatalf("UNSPECIFIED 轉成 %q，預期空字串", got)
	}
	if got := EnumFromProto[appType](contentpb.AppType(9)); got != "9" {
		t.Fatalf("不認得的數字轉成 %q，預期 \"9\"", got)
	}
	if got := EnumToProto[contentpb.AppType](appType("BUYER")); got != contentpb.AppType_APP_TYPE_BUYER {
		t.Fatalf("EnumToProto = %v", got)
	}
	if got := EnumToProto[contentpb.AppType](appType("WEB")); got != contentpb.AppType_APP_TYPE_UNSPECIFIED {
		t.Fatalf("契約沒有的值轉成 %v，預期 UNSPECIFIED", got)
	}

	if got := EnumMismatches[contentpb.AppType]([]appType{"BUYER", "SELLER"}); len(got) != 0 {
		t.Fatalf("一致時 = %v", got)
	}
	got := EnumMismatches[contentpb.AppType]([]appType{"BUYER", "WEB"})
	want := []string{
		`模組的 "WEB" 在 hawkr.content.v1.AppType 沒有對應的值`,
		"hawkr.content.v1.AppType 的 APP_TYPE_SELLER 不是模組的值",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("EnumMismatches = %q", got)
	}
}

func TestPageTokenIsBoundToItsScope(t *testing.T) {
	key := []byte{1, 2, 3}
	tok := EncodePageToken("/svc/List?cat=湯品", key)
	got, err := DecodePageToken("/svc/List?cat=湯品", tok)
	if err != nil || string(got) != string(key) {
		t.Fatalf("解回 = %v, %v", got, err)
	}
	if EncodePageToken("/svc/List", nil) != "" {
		t.Fatal("沒有下一頁時應回空字串")
	}
	if got, err := DecodePageToken("/svc/List", ""); got != nil || err != nil {
		t.Fatalf("空的 token 是第一頁：%v, %v", got, err)
	}
	for name, bad := range map[string]string{
		"換了查詢條件":    EncodePageToken("/svc/List?cat=甜點", key),
		"不是 base64": "***",
		"太短":        EncodePageToken("/svc/List?cat=湯品", key)[:4],
	} {
		if _, err := DecodePageToken("/svc/List?cat=湯品", bad); codeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s：err = %v", name, err)
		}
	}
}

func TestApplyUpdateMask(t *testing.T) {
	created := timestamppb.New(timestamppb.Now().AsTime().Add(-time.Hour))
	cur := func() *adminpb.Banner {
		return &adminpb.Banner{
			Id: "b1", Title: "舊標題", ButtonText: "舊按鈕", Active: true, DisplayOrder: 3,
			StartTime: timestamppb.New(timestamppb.Now().AsTime()), CreateTime: created, Etag: "3",
			Action: &contentpb.BannerAction{Kind: &contentpb.BannerAction_Url{Url: "https://a"}},
		}
	}
	src := &adminpb.Banner{Id: "b1", Title: "新標題", Active: false, Etag: "3", PreviewImageStagedToken: "p2",
		Action: &contentpb.BannerAction{Kind: &contentpb.BannerAction_ProductId{ProductId: "p9"}}}

	t.Run("列出的欄位照 src，包括零值與沒有值", func(t *testing.T) {
		dst := cur()
		if err := ApplyUpdateMask(dst, src, &fieldmaskpb.FieldMask{Paths: []string{"active", "start_time", "action", "preview_image_staged_token"}}); err != nil {
			t.Fatal(err)
		}
		if dst.GetActive() || dst.GetStartTime() != nil || dst.GetAction().GetProductId() != "p9" || dst.GetTitle() != "舊標題" ||
			dst.GetPreviewImageStagedToken() != "p2" {
			t.Fatalf("= %v", dst)
		}
	})
	t.Run("沒帶 mask：只套 src 裡非零值的欄位", func(t *testing.T) {
		dst := cur()
		if err := ApplyUpdateMask(dst, src, nil); err != nil {
			t.Fatal(err)
		}
		if dst.GetTitle() != "新標題" || !dst.GetActive() || dst.GetButtonText() != "舊按鈕" || dst.GetAction().GetProductId() != "p9" {
			t.Fatalf("= %v", dst)
		}
	})
	t.Run("*：所有欄位，OUTPUT_ONLY 與 IDENTIFIER 除外", func(t *testing.T) {
		dst := cur()
		if err := ApplyUpdateMask(dst, src, &fieldmaskpb.FieldMask{Paths: []string{"*"}}); err != nil {
			t.Fatal(err)
		}
		want := proto.Clone(src).(*adminpb.Banner)
		want.CreateTime = created
		if !proto.Equal(dst, want) {
			t.Fatalf("= %v", dst)
		}
	})
	t.Run("OUTPUT_ONLY 與 IDENTIFIER 的欄位列在 mask 裡也不複製", func(t *testing.T) {
		dst := cur()
		other := &adminpb.Banner{Id: "b2", CreateTime: timestamppb.Now()}
		if err := ApplyUpdateMask(dst, other, &fieldmaskpb.FieldMask{Paths: []string{"id", "create_time"}}); err != nil {
			t.Fatal(err)
		}
		if dst.GetId() != "b1" || !proto.Equal(dst.GetCreateTime(), created) {
			t.Fatalf("= %v", dst)
		}
	})
	t.Run("IMMUTABLE 的欄位不同時回錯，相同時不動", func(t *testing.T) {
		gate := func() *adminpb.AppVersionGate {
			return &adminpb.AppVersionGate{AppType: contentpb.AppType_APP_TYPE_BUYER, MinimumVersion: "1.0.0"}
		}
		same := &adminpb.AppVersionGate{AppType: contentpb.AppType_APP_TYPE_BUYER, MinimumVersion: "2.0.0"}
		dst := gate()
		if err := ApplyUpdateMask(dst, same, &fieldmaskpb.FieldMask{Paths: []string{"app_type", "minimum_version"}}); err != nil || dst.GetMinimumVersion() != "2.0.0" {
			t.Fatalf("相同的值：err = %v、%v", err, dst)
		}
		changed := &adminpb.AppVersionGate{AppType: contentpb.AppType_APP_TYPE_SELLER}
		if err := ApplyUpdateMask(gate(), changed, &fieldmaskpb.FieldMask{Paths: []string{"app_type"}}); codeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("改了 IMMUTABLE 的欄位：err = %v", err)
		}
	})
	for _, p := range []string{"no_such_field", "action.url", "buttonText"} {
		if err := ApplyUpdateMask(cur(), src, &fieldmaskpb.FieldMask{Paths: []string{p}}); codeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("路徑 %q：err = %v", p, err)
		}
	}
}

func codeOf(err error) connect.Code {
	ce := toConnect(context.Background(), err).err
	if ce == nil {
		return 0
	}
	return ce.Code()
}

func TestLocalizedMessageCarriesTheMessageLocale(t *testing.T) {
	for _, l := range []uitext.Locale{uitext.ZhTW, uitext.EN} {
		got := LocalizedMessage(uitext.TestMessage(l, "文字"))
		if got.GetLocale() != string(l) || got.GetMessage() != "文字" {
			t.Errorf("%s：%v", l, got)
		}
	}
}

func TestTransportTextComesFromTheCatalogWithTheResolvedLocale(t *testing.T) {
	want := map[connect.Code]string{
		connect.CodeUnauthenticated:   "You are not signed in",
		connect.CodePermissionDenied:  "You don't have permission to do this",
		connect.CodeUnavailable:       "Service temporarily unavailable",
		connect.CodeInternal:          "Something went wrong",
		connect.CodeDeadlineExceeded:  "Service temporarily unavailable",
		connect.CodeResourceExhausted: "Too many requests. Please try again later",
	}
	ctx := uitext.WithLocale(context.Background(), uitext.EN)
	for code, text := range want {
		m := CommonText(ctx, code)
		if m.String() != text {
			t.Errorf("%v：文字 %q，want %q", code, m.String(), text)
		}
		zh, _ := uitext.For(uitext.ZhTW).CommonError(strings.ToUpper(code.String()))
		if m.String() == zh.String() && m.Lang() != uitext.ZhTW {
			t.Errorf("%v：文字是 zh-TW 的字，locale 卻標成 %q", code, m.Lang())
		}
	}
	ce := toConnect(ctx, userError(connect.CodeUnauthenticated, CommonText(ctx, connect.CodeUnauthenticated))).err
	var lm *errdetails.LocalizedMessage
	for _, d := range ce.Details() {
		if v, err := d.Value(); err == nil {
			if m, ok := v.(*errdetails.LocalizedMessage); ok {
				lm = m
			}
		}
	}
	if lm == nil || lm.GetLocale() != "en" || lm.GetMessage() != "You are not signed in" {
		t.Errorf("LocalizedMessage = %v", lm)
	}
	ce = toConnect(ctx, fmt.Errorf("查詢：%w", context.DeadlineExceeded)).err
	for _, d := range ce.Details() {
		if v, err := d.Value(); err == nil {
			if m, ok := v.(*errdetails.LocalizedMessage); ok && m.GetLocale() != "en" {
				t.Errorf("逾時的 LocalizedMessage locale = %q", m.GetLocale())
			}
		}
	}
}

func TestSameNameFieldMapping(t *testing.T) {
	withPageSize := (&adminpb.ListBannersRequest{}).ProtoReflect().Descriptor()
	noMatch := (&timestamppb.Timestamp{}).ProtoReflect().Descriptor()
	pageSize := func() error { return apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid").On("PageSize") }
	cases := []struct {
		name     string
		err      error
		want     []string
		unmapped []string
	}{
		{"請求有同名欄位：自動對應", &requestError{err: pageSize(), desc: withPageSize}, []string{"page_size"}, nil},
		{"請求沒有同名欄位：維持沒對應", &requestError{err: pageSize(), desc: noMatch}, nil, []string{"PageSize"}},
		{"沒有請求訊息：維持沒對應", pageSize(), nil, []string{"PageSize"}},
		{"明列的對應優先於自動規則", &requestError{err: WithFieldPaths(pageSize(), FieldPaths{"PageSize": "max_results"}), desc: withPageSize}, []string{"max_results"}, nil},
		{"索引欄位不套用自動規則", &requestError{err: apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid").On("PageSize[1]"), desc: withPageSize}, nil, []string{"PageSize[1]"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := toConnect(context.Background(), c.err)
			_, _, fields := detailsOf(t, got.err)
			if fmt.Sprint(fields) != fmt.Sprint(c.want) || fmt.Sprint(got.unmapped) != fmt.Sprint(c.unmapped) {
				t.Fatalf("欄位 = %v、沒對應到 %v，預期 %v、%v", fields, got.unmapped, c.want, c.unmapped)
			}
		})
	}
}

func TestSnakeCase(t *testing.T) {
	for in, want := range map[string]string{"PageSize": "page_size", "RequestID": "request_id", "ID": "id", "StoreID": "store_id", "Body": "body", "OrderNo": "order_no", "URLPath": "url_path"} {
		if got := snakeCase(in); got != want {
			t.Errorf("snakeCase(%q) = %q，預期 %q", in, got, want)
		}
	}
}

func TestRequireAccount(t *testing.T) {
	ctx := context.Background()
	if _, err := RequireAccount(ctx); !errors.Is(err, ErrNoPrincipal) || !toConnect(ctx, err).internal {
		t.Errorf("沒有呼叫者：err = %v，預期沒有分類的 ErrNoPrincipal（internal）", err)
	}
	admin := WithPrincipal(ctx, identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(1)})
	_, err := RequireAccount(admin)
	if connect.CodeOf(toConnect(admin, err).err) != connect.CodePermissionDenied || !strings.Contains(err.Error(), "a customer account is required") {
		t.Errorf("管理員：err = %v，預期 PermissionDenied「需要顧客帳號」", err)
	}
	acct := WithPrincipal(ctx, identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(7)})
	if p, err := RequireAccount(acct); err != nil || p.AccountID != idfixture.Account(7) {
		t.Errorf("顧客帳號：%+v, %v", p, err)
	}
}

func TestRequireAdmin(t *testing.T) {
	ctx := context.Background()
	if _, err := RequireAdmin(ctx); !errors.Is(err, ErrNoPrincipal) || !toConnect(ctx, err).internal {
		t.Errorf("沒有呼叫者：err = %v，預期沒有分類的 ErrNoPrincipal（internal）", err)
	}
	acct := WithPrincipal(ctx, identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(7)})
	_, err := RequireAdmin(acct)
	if connect.CodeOf(toConnect(acct, err).err) != connect.CodePermissionDenied || !strings.Contains(err.Error(), "an administrator is required") {
		t.Errorf("顧客帳號：err = %v，預期 PermissionDenied「需要管理員」", err)
	}
	admin := WithPrincipal(ctx, identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(1)})
	if id, err := RequireAdmin(admin); err != nil || id != idfixture.Admin(1) {
		t.Errorf("管理員：%s, %v", id, err)
	}
}

func localesOf(t *testing.T, err *connect.Error) (message string, locales []string) {
	t.Helper()
	for _, d := range err.Details() {
		v, derr := d.Value()
		if derr != nil {
			t.Fatal(derr)
		}
		switch m := v.(type) {
		case *errdetails.LocalizedMessage:
			message = m.GetMessage()
			locales = append(locales, "message:"+m.GetLocale())
		case *errdetails.BadRequest:
			for _, f := range m.GetFieldViolations() {
				locales = append(locales, f.GetField()+":"+f.GetLocalizedMessage().GetLocale())
			}
		}
	}
	return message, locales
}

func TestAppErrLocalizedMessageKeepsTheMessageLocale(t *testing.T) {
	en := uitext.TestMessage(uitext.EN, "The prompt is too long")
	ctx := uitext.WithLocale(context.Background(), uitext.EN)
	msg, locales := localesOf(t, toConnect(ctx, apperr.ForUser(apperr.KindInvalidInput, en).On("Prompt")).err)
	if msg != en.String() || !slices.Equal(locales, []string{"message:en"}) {
		t.Fatalf("en：message = %q，locales = %v", msg, locales)
	}
	ce := toConnect(ctx, WithFieldPaths(apperr.ForUser(apperr.KindInvalidInput, en).On("Prompt"), FieldPaths{"Prompt": "prompt"})).err
	_, locales = localesOf(t, ce)
	if !slices.Equal(locales, []string{"message:en", "prompt:en"}) {
		t.Fatalf("en 欄位：locales = %v", locales)
	}
	_, locales = localesOf(t, toConnect(ctx, apperr.ForUser(apperr.KindNotFound, uitext.TestMessage(uitext.ZhTW, "找不到"))).err)
	if !slices.Equal(locales, []string{"message:zh-TW"}) {
		t.Fatalf("字面值：locales = %v", locales)
	}
}

func TestCommonFailureKeepsTheRequestLocale(t *testing.T) {
	for l, want := range map[uitext.Locale]string{uitext.EN: "en", uitext.ZhTW: "zh-TW"} {
		ctx := uitext.WithLocale(context.Background(), l)
		msg, locales := localesOf(t, toConnect(ctx, CommonFailure(ctx, connect.CodePermissionDenied)).err)
		if want := []string{"message:" + want}; !slices.Equal(locales, want) || msg != CommonText(ctx, connect.CodePermissionDenied).String() {
			t.Errorf("%s：message = %q，locales = %v", l, msg, locales)
		}
	}
}
