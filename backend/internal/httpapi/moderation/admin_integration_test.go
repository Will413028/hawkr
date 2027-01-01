//go:build integration

package moderation_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
	"uuid"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"

	"github.com/Will413028/hawkr/backend/internal/httpapi/httpapitest"

	"connectrpc.com/connect"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
	httpbuyer "github.com/Will413028/hawkr/backend/internal/httpapi/buyer"
	ch "github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	adminidentityconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/identity/v1alpha1/identityv1alpha1connect"
	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1/moderationv1alpha1connect"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1alpha1"
	appconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1alpha1/moderationv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	catalogmod "github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type noDashboardOrders struct{}

func (noDashboardOrders) SalesStats(context.Context, uuid.UUID, []httpseller.SalesWindow) ([]httpseller.SalesStats, error) {
	return nil, errors.New("not used")
}

func (noDashboardOrders) StatusCounts(context.Context, uuid.UUID) (httpseller.OrderStatusCounts, error) {
	return httpseller.OrderStatusCounts{}, errors.New("not used")
}

type adminStack struct {
	db              *db.DB
	now             *time.Time
	uploads         *httpapitest.Uploads
	identity        *identity.Module
	buyers          *buyer.Module
	social          *social.Module
	sellers         *seller.Reader
	sellerMod       *seller.Module
	moderation      *moderation.Module
	customerAccount uuid.UUID
	app             appconnect.ModerationAppServiceClient
	admin           moderationv1alpha1connect.ModerationAdminServiceClient
	noRole          moderationv1alpha1connect.ModerationAdminServiceClient
	customer        moderationv1alpha1connect.ModerationAdminServiceClient
	visitor         moderationv1alpha1connect.ModerationAdminServiceClient
	accounts        adminidentityconnect.IdentityAdminServiceClient
}

func bearer(token string) connect.ClientOption {
	return connect.WithInterceptors(connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			req.Header().Set("Authorization", "Bearer "+token)
			return next(ctx, req)
		}
	}))
}

func startAdminStack(t *testing.T) *adminStack {
	t.Helper()
	d := pg.NewDB(t, httpapitest.Migrations()...)
	dev, err := identity.NewDevAuth(nil)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.DiscardHandler)
	bus := events.NewBus()
	now := time.Now().UTC()
	clock := func() time.Time { return now }
	stack := httpapitest.New(t, d, bus, httpapitest.Options{Now: clock, Logger: log, Providers: identity.Providers{Admin: dev.Admins()}})
	id, buyers, sellers, socialModule, mod := stack.Identity, stack.Buyer, stack.Seller, stack.Social, stack.Moderation
	events.Subscribe(bus, buyers.OnAccountCreated)
	reader := seller.NewReader(d, clock, slog.New(slog.DiscardHandler))
	images, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	h, err := httpapi.NewHandler(httpapi.Deps{Prospect: &prospect.Module{}, Idempotency: &idempotency.Store{}, Procurement: &procurement.Module{}, Catalog: &catalogmod.Module{}, ImageAI: &imageai.Module{}, Assistant: &assistant.Module{},
		Ready: d.Ping, Identity: id, Seller: sellers, Shipping: stack.Shipping, Social: socialModule, Buyer: buyers, Images: images, Logger: log, Deletion: stack.Offboarding,
		Delegation: stack.Delegation, Stats: ch.Stats(t), WebOrigin: ch.WebOrigin(t), ClosingOrders: struct{ httpseller.ClosingOrders }{}, DashboardOrders: noDashboardOrders{}, DashboardBudget: time.Minute,
		Discovery: &discovery.Module{}, ReviewQueue: &reviewqueue.Module{}, Review: &review.Module{}, CRM: &crm.Module{}, Coupon: &coupon.Module{}, Cart: &cart.Module{}, Ordering: &ordering.Module{}, IM: &im.Module{}, BizCalendar: &bizcalendar.Store{}, Payment: &payment.Module{}, Moderation: mod, Notification: &notification.Module{},
		BuyerPorts: httpbuyer.Ports{Stores: sellers},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	ownerToken, err := dev.AdminToken("dev_admin_moderation_owner")
	if err != nil {
		t.Fatal(err)
	}
	ch.GrantAdminOwner(t, id, ownerToken)
	noRoleToken, err := dev.AdminToken("dev_admin_moderation_norole")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := id.Authenticate(t.Context(), noRoleToken); err != nil {
		t.Fatal(err)
	}
	customerAccount, customerToken, err := id.DevNewSession(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	hc := srv.Client()
	return &adminStack{
		db: d, uploads: httpapitest.NewUploads(d, stack.Media), now: &now, identity: id, buyers: buyers, social: socialModule, sellers: reader, sellerMod: sellers, moderation: mod,
		customerAccount: customerAccount, app: appconnect.NewModerationAppServiceClient(hc, srv.URL, bearer(customerToken)),
		admin:    moderationv1alpha1connect.NewModerationAdminServiceClient(hc, srv.URL, bearer(ownerToken)),
		noRole:   moderationv1alpha1connect.NewModerationAdminServiceClient(hc, srv.URL, bearer(noRoleToken)),
		customer: moderationv1alpha1connect.NewModerationAdminServiceClient(hc, srv.URL, bearer(customerToken)),
		visitor:  moderationv1alpha1connect.NewModerationAdminServiceClient(hc, srv.URL),
		accounts: adminidentityconnect.NewIdentityAdminServiceClient(hc, srv.URL, bearer(ownerToken)),
	}
}

func (s *adminStack) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := s.db.Conn(t.Context()).QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
	return n
}

func (s *adminStack) newBuyer(t *testing.T) uuid.UUID {
	t.Helper()
	var accountID uuid.UUID
	if err := s.db.Conn(t.Context()).QueryRow(t.Context(), "INSERT INTO identity.accounts (id) VALUES ($1) RETURNING id", uuid.NewV7()).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	if err := s.buyers.OnAccountCreated(t.Context(), identity.AccountCreated{AccountID: accountID, Name: "買家"}); err != nil {
		t.Fatal(err)
	}
	p, err := s.buyers.Profile(t.Context(), accountID)
	if err != nil {
		t.Fatal(err)
	}
	return p.BuyerID
}

type world struct {
	storeID                           uuid.UUID
	postOpen, postClosed, commentOpen string
	commentAuthor                     uuid.UUID
}

func (s *adminStack) world(t *testing.T) world {
	t.Helper()
	ctx := t.Context()
	now := time.Now()
	accountID, err := sellerfixture.NewAccount(ctx, s.db, now)
	if err != nil {
		t.Fatal(err)
	}
	storeID, err := sellerfixture.ExposableStore(ctx, s.db, accountID, now, shippingfixture.DefaultProfile(s.db, func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	st, err := s.sellers.Store(ctx, storeID)
	if err != nil {
		t.Fatal(err)
	}
	post := func(body string) social.Post {
		image := s.uploads.Public(t, media.Uploader{AccountID: accountID}, body)
		p, err := s.social.CreatePost(ctx, st, social.CreatePostInput{Body: body, ImageToken: image.Token, Publish: true}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	first, second := post("第一篇"), post("第二篇")
	author := s.newBuyer(t)
	comment, err := s.social.CreateComment(ctx, social.Caller{BuyerID: author}, social.CommentInput{PostID: first.ID, Body: "留言"})
	if err != nil {
		t.Fatal(err)
	}
	reporter := s.newBuyer(t)
	submit := func(target moderation.Target) string {
		r, err := s.moderation.SubmitReport(ctx, moderation.SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: target, Category: policy.Spam})
		if err != nil {
			t.Fatal(err)
		}
		return r.Case.ID.String()
	}
	w := world{
		storeID:     storeID,
		postClosed:  submit(moderation.Target{Kind: moderation.TargetPost, ContentID: second.ID}),
		postOpen:    submit(moderation.Target{Kind: moderation.TargetPost, ContentID: first.ID}),
		commentOpen: submit(moderation.Target{Kind: moderation.TargetComment, ContentID: comment.ID}),

		commentAuthor: author,
	}
	got, err := s.admin.GetCase(ctx, connect.NewRequest(&adminpb.GetCaseRequest{Id: w.postClosed}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.admin.DecideCase(ctx, connect.NewRequest(&adminpb.DecideCaseRequest{
		Id: w.postClosed, Etag: got.Msg.GetCase().GetEtag(), Decision: adminpb.CaseDecision_CASE_DECISION_NO_VIOLATION,
	})); err != nil {
		t.Fatal(err)
	}
	return w
}

func caseIDs(cases []*adminpb.Case) []string {
	out := make([]string, len(cases))
	for i, c := range cases {
		out[i] = c.GetId()
	}
	return out
}

func wantSet(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	g, w := slices.Clone(got), slices.Clone(want)
	slices.Sort(g)
	slices.Sort(w)
	if !slices.Equal(g, w) {
		t.Fatalf("%s = %v，預期 %v", what, got, want)
	}
}

func wantCode(t *testing.T, what string, err error, want connect.Code) {
	t.Helper()
	if connect.CodeOf(err) != want {
		t.Fatalf("%s：err=%v，預期 %v", what, err, want)
	}
}

func TestModerationAdminMethodsRequirePermissions(t *testing.T) {
	t.Parallel()
	s := startAdminStack(t)
	w := s.world(t)
	ctx := t.Context()
	for name, c := range map[string]moderationv1alpha1connect.ModerationAdminServiceClient{"noRole": s.noRole, "customer": s.customer, "visitor": s.visitor} {
		want := connect.CodePermissionDenied
		if name == "visitor" {
			want = connect.CodeUnauthenticated
		}
		_, err := c.ListCases(ctx, connect.NewRequest(&adminpb.ListCasesRequest{}))
		wantCode(t, name+" ListCases", err, want)
		_, err = c.GetCase(ctx, connect.NewRequest(&adminpb.GetCaseRequest{Id: w.postOpen}))
		wantCode(t, name+" GetCase", err, want)
		_, err = c.ListReports(ctx, connect.NewRequest(&adminpb.ListReportsRequest{}))
		wantCode(t, name+" ListReports", err, want)
		_, err = c.ListEnforcedBuyers(ctx, connect.NewRequest(&adminpb.ListEnforcedBuyersRequest{}))
		wantCode(t, name+" ListEnforcedBuyers", err, want)
		_, err = c.DecideCase(ctx, connect.NewRequest(&adminpb.DecideCaseRequest{Id: w.postOpen, Etag: "1", Decision: adminpb.CaseDecision_CASE_DECISION_NO_VIOLATION}))
		wantCode(t, name+" DecideCase", err, want)
	}
	if n := s.count(t, "SELECT count(*) FROM moderation.cases WHERE closed_at IS NULL"); n != 2 {
		t.Fatalf("被擋的請求不能結案：進行中 %d，預期 2", n)
	}
}

func TestListCasesFiltersAndPagesThroughTheConnectEntry(t *testing.T) {
	t.Parallel()
	s := startAdminStack(t)
	w := s.world(t)
	ctx := t.Context()
	list := func(req *adminpb.ListCasesRequest) *adminpb.ListCasesResponse {
		res, err := s.admin.ListCases(ctx, connect.NewRequest(req))
		if err != nil {
			t.Fatal(err)
		}
		return res.Msg
	}
	wantSet(t, "全部", caseIDs(list(&adminpb.ListCasesRequest{}).GetCases()), w.postOpen, w.postClosed, w.commentOpen)
	wantSet(t, "進行中", caseIDs(list(&adminpb.ListCasesRequest{State: adminpb.CaseState_CASE_STATE_OPEN}).GetCases()), w.postOpen, w.commentOpen)
	closed := list(&adminpb.ListCasesRequest{State: adminpb.CaseState_CASE_STATE_CLOSED}).GetCases()
	wantSet(t, "已結案", caseIDs(closed), w.postClosed)
	if closed[0].GetState() != adminpb.CaseState_CASE_STATE_CLOSED || closed[0].GetDecision() != adminpb.CaseDecision_CASE_DECISION_NO_VIOLATION || closed[0].GetResolveTime() == nil {
		t.Fatalf("已結案的案件欄位：%+v", closed[0])
	}
	wantSet(t, "貼文", caseIDs(list(&adminpb.ListCasesRequest{TargetKinds: []commonpb.SubjectKind{commonpb.SubjectKind_SUBJECT_KIND_POST}}).GetCases()), w.postOpen, w.postClosed)
	wantSet(t, "留言", caseIDs(list(&adminpb.ListCasesRequest{TargetKinds: []commonpb.SubjectKind{commonpb.SubjectKind_SUBJECT_KIND_COMMENT}}).GetCases()), w.commentOpen)
	wantSet(t, "進行中的貼文", caseIDs(list(&adminpb.ListCasesRequest{
		State: adminpb.CaseState_CASE_STATE_OPEN, TargetKinds: []commonpb.SubjectKind{commonpb.SubjectKind_SUBJECT_KIND_POST},
	}).GetCases()), w.postOpen)

	var got []string
	token := ""
	for range 5 {
		page := list(&adminpb.ListCasesRequest{PageSize: 1, PageToken: token})
		got = append(got, caseIDs(page.GetCases())...)
		if token = page.GetNextPageToken(); token == "" {
			break
		}
	}
	if token != "" {
		t.Fatal("分頁沒有結束")
	}
	wantSet(t, "分頁走完", got, w.postOpen, w.postClosed, w.commentOpen)

	_, err := s.admin.ListCases(ctx, connect.NewRequest(&adminpb.ListCasesRequest{State: adminpb.CaseState(99)}))
	wantCode(t, "不認得的狀態", err, connect.CodeInvalidArgument)
	_, err = s.admin.ListCases(ctx, connect.NewRequest(&adminpb.ListCasesRequest{PageSize: -1}))
	wantCode(t, "負的 page_size", err, connect.CodeInvalidArgument)
	_, err = s.admin.ListCases(ctx, connect.NewRequest(&adminpb.ListCasesRequest{PageToken: "garbage"}))
	wantCode(t, "壞的 page_token", err, connect.CodeInvalidArgument)
}

func TestGetCaseAndNotFound(t *testing.T) {
	t.Parallel()
	s := startAdminStack(t)
	w := s.world(t)
	res, err := s.admin.GetCase(t.Context(), connect.NewRequest(&adminpb.GetCaseRequest{Id: w.postOpen}))
	if err != nil {
		t.Fatal(err)
	}
	if res.Msg.GetCase().GetId() != w.postOpen || res.Msg.GetCase().GetState() != adminpb.CaseState_CASE_STATE_OPEN || res.Msg.GetCase().GetEtag() == "" ||
		res.Msg.GetCase().GetReportCount() != 1 {
		t.Fatalf("response = %+v", res.Msg)
	}
	reports, err := s.admin.ListCaseReports(t.Context(), connect.NewRequest(&adminpb.ListCaseReportsRequest{CaseId: w.postOpen}))
	if err != nil {
		t.Fatal(err)
	}
	if len(reports.Msg.GetReports()) != 1 || reports.Msg.GetReports()[0].Outcome != nil || reports.Msg.GetNextPageToken() != "" {
		t.Fatalf("reports = %+v", reports.Msg)
	}
	_, err = s.admin.ListCaseReports(t.Context(), connect.NewRequest(&adminpb.ListCaseReportsRequest{CaseId: uuid.New().String()}))
	wantCode(t, "不存在案件的檢舉", err, connect.CodeNotFound)
	_, err = s.admin.GetCase(t.Context(), connect.NewRequest(&adminpb.GetCaseRequest{Id: uuid.New().String()}))
	wantCode(t, "不存在的案件", err, connect.CodeNotFound)
}

func TestDecideCaseClosesAndRejectsStaleEtags(t *testing.T) {
	t.Parallel()
	s := startAdminStack(t)
	w := s.world(t)
	ctx := t.Context()
	cur, err := s.admin.GetCase(ctx, connect.NewRequest(&adminpb.GetCaseRequest{Id: w.postOpen}))
	if err != nil {
		t.Fatal(err)
	}
	etag := cur.Msg.GetCase().GetEtag()

	_, err = s.admin.DecideCase(ctx, connect.NewRequest(&adminpb.DecideCaseRequest{Id: w.postOpen, Decision: adminpb.CaseDecision_CASE_DECISION_NO_VIOLATION}))
	wantCode(t, "缺 etag", err, connect.CodeInvalidArgument)
	_, err = s.admin.DecideCase(ctx, connect.NewRequest(&adminpb.DecideCaseRequest{Id: w.postOpen, Etag: etag + "9", Decision: adminpb.CaseDecision_CASE_DECISION_NO_VIOLATION}))
	wantCode(t, "過期的 etag", err, connect.CodeAborted)

	res, err := s.admin.DecideCase(ctx, connect.NewRequest(&adminpb.DecideCaseRequest{Id: w.postOpen, Etag: etag, Decision: adminpb.CaseDecision_CASE_DECISION_NO_VIOLATION}))
	if err != nil {
		t.Fatal(err)
	}
	c := res.Msg.GetCase()
	if c.GetState() != adminpb.CaseState_CASE_STATE_CLOSED || c.GetDecision() != adminpb.CaseDecision_CASE_DECISION_NO_VIOLATION || c.GetDecidedBy() == "" ||
		c.GetReportCount() != 1 {
		t.Fatalf("結案的回應：%+v", res.Msg)
	}
	decidedReports, err := s.admin.ListCaseReports(ctx, connect.NewRequest(&adminpb.ListCaseReportsRequest{CaseId: w.postOpen}))
	if err != nil {
		t.Fatal(err)
	}
	if len(decidedReports.Msg.GetReports()) != 1 || decidedReports.Msg.GetReports()[0].GetOutcome() != pb.ReportOutcome_REPORT_OUTCOME_NO_VIOLATION {
		t.Fatalf("結案後的檢舉：%+v", decidedReports.Msg)
	}
	if n := s.count(t, "SELECT count(*) FROM adminaudit.records WHERE action = $1 AND target_type = 'moderation_case' AND target_id = $2",
		moderationv1alpha1connect.ModerationAdminServiceDecideCaseProcedure, w.postOpen); n != 1 {
		t.Fatalf("後台動作紀錄 %d 筆，預期 1", n)
	}

	for _, e := range []string{etag, c.GetEtag()} {
		_, err = s.admin.DecideCase(ctx, connect.NewRequest(&adminpb.DecideCaseRequest{Id: w.postOpen, Etag: e, Decision: adminpb.CaseDecision_CASE_DECISION_NO_VIOLATION}))
		wantCode(t, "已結案再決定", err, connect.CodeAborted)
	}
}
