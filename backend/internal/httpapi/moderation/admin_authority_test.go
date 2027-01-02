package moderation

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/type/date"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1/moderationv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type authorityModule struct {
	Sanctions
	create   moderation.CreateAuthorityOrderInput
	list     moderation.AuthorityOrderListInput
	complete moderation.CompleteAuthorityOrderInput
	extend   moderation.ExtendAuthorityOrderHoldInput
	notice   moderation.RecordAuthorityTargetNoticeInput
	revoke   moderation.RevokeAuthorityOrderInput
	order    moderation.AdminAuthorityOrder
	page     moderation.AdminAuthorityOrderPage
	err      error
	calls    int
}

func (m *authorityModule) CreateAuthorityOrder(_ context.Context, in moderation.CreateAuthorityOrderInput) (moderation.CreateAuthorityOrderResult, error) {
	m.create, m.calls = in, m.calls+1
	return moderation.CreateAuthorityOrderResult{Order: m.order}, m.err
}

func (m *authorityModule) AuthorityOrders(_ context.Context, in moderation.AuthorityOrderListInput) (moderation.AdminAuthorityOrderPage, error) {
	m.list = in
	return m.page, m.err
}

func (m *authorityModule) AuthorityOrder(context.Context, ids.AuthorityOrderID) (moderation.AdminAuthorityOrder, error) {
	return m.order, m.err
}

func (m *authorityModule) CompleteAuthorityOrder(_ context.Context, in moderation.CompleteAuthorityOrderInput) (moderation.AdminAuthorityOrder, error) {
	m.complete, m.calls = in, m.calls+1
	return m.order, m.err
}

func (m *authorityModule) ExtendAuthorityOrderHold(_ context.Context, in moderation.ExtendAuthorityOrderHoldInput) (moderation.AdminAuthorityOrder, error) {
	m.extend, m.calls = in, m.calls+1
	return m.order, m.err
}

func (m *authorityModule) RecordAuthorityTargetNotice(_ context.Context, in moderation.RecordAuthorityTargetNoticeInput) (moderation.AdminAuthorityOrder, error) {
	m.notice, m.calls = in, m.calls+1
	return m.order, m.err
}

func (m *authorityModule) RevokeAuthorityOrder(_ context.Context, in moderation.RevokeAuthorityOrderInput) (moderation.RevokeAuthorityOrderResult, error) {
	m.revoke, m.calls = in, m.calls+1
	return moderation.RevokeAuthorityOrderResult{Order: m.order, AlreadyRevoked: true}, m.err
}

func authorityFixture(completed bool) moderation.AdminAuthorityOrder {
	store := idfixture.Store(12)
	name := "範例小農"
	recheck := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	o := moderation.AuthorityOrder{
		ID: ids.New[ids.AuthorityOrderID](uuid.NewV7), Agency: "衛生局", DocumentNo: "字第 1 號", ReceivedAt: governanceNow, Kind: moderation.AuthorityDataRequest, Summary: "調取", DueAt: governanceNow.Add(72 * time.Hour),
		HoldUntil: governanceNow.Add(retention.Period(retention.AuthorityOrder)), RegisteredAt: governanceNow, RegisteredByAdminID: idfixture.Admin(7), Version: 3,
		Targets: []moderation.AuthorityOrderTarget{
			{AccountID: idfixture.Account(5), StoreID: &store, ProductIDs: []string{"p1"}, Stores: []moderation.AuthorityTargetStore{{StoreID: idfixture.Store(12), StoreName: &name, Coverage: moderation.CoverageHeld}}},
			{Position: 1, AccountID: idfixture.Account(6), NoSellerData: true, ClearingStarted: true},
		},
		HoldExtensions: []moderation.AuthorityHoldExtension{{From: governanceNow, To: governanceNow.Add(time.Hour), Cause: moderation.HoldExtensionAdmin, Reason: "訴訟", AdminID: idfixture.Admin(9), CreatedAt: governanceNow}},
	}
	if !completed {
		o.Deadline = &model.Deadline{Start: o.ReceivedAt, Due: o.DueAt}
	}
	if completed {
		o.Completed = &moderation.AuthorityCompletion{At: governanceNow.Add(time.Hour), AdminID: idfixture.Admin(8), Summary: "已回覆"}
		o.Targets[0].Notice = &moderation.AuthorityNotice{Kind: moderation.AuthorityNoticeWithheld, RecheckOn: &recheck, RecordedAt: governanceNow, RecordedByAdminID: idfixture.Admin(8)}
	}
	return moderation.AdminAuthorityOrder{AuthorityOrder: o, Availability: o.Availability(), HoldActive: true}
}

func TestAuthorityEnumsMatchTheModule(t *testing.T) {
	for name, got := range map[string][]string{
		"AuthorityOrderKind":              rpc.EnumMismatches[adminpb.AuthorityOrderKind](moderation.AuthorityOrderKindValues()),
		"AuthorityOrderState":             rpc.EnumMismatches[adminpb.AuthorityOrderState](moderation.AuthorityOrderStateValues()),
		"AuthorityTargetNoticeKind":       rpc.EnumMismatches[adminpb.AuthorityTargetNoticeKind](moderation.AuthorityNoticeKindValues()),
		"AuthorityHoldExtensionCause":     rpc.EnumMismatches[adminpb.AuthorityHoldExtensionCause](moderation.HoldExtensionCauseValues()),
		"AuthorityOrderUnavailableReason": rpc.EnumMismatches[adminpb.AuthorityOrderUnavailableReason](moderation.AuthorityOrderBlockValues()),
		"AuthorityStoreCoverage": rpc.EnumMismatches[adminpb.AuthorityStoreCoverage]([]moderation.StoreCoverage{
			moderation.CoverageHeld, moderation.CoveragePurgedBeforeRegistration, moderation.CoverageHoldEnded, moderation.CoveragePurgedAfterHoldEnded, moderation.CoverageHoldReleasedByRevocation,
		}),
	} {
		if len(got) != 0 {
			t.Errorf("%s：%v", name, got)
		}
	}
}

func TestAuthorityFieldPathsExistInTheRequests(t *testing.T) {
	for name, c := range map[string]struct {
		paths rpc.FieldPaths
		req   interface{ ProtoReflect() protoreflect.Message }
	}{
		"create":   {createAuthorityOrderPaths, &adminpb.CreateAuthorityOrderRequest{}},
		"complete": {completeAuthorityOrderPaths, &adminpb.CompleteAuthorityOrderRequest{}},
		"extend":   {extendAuthorityHoldPaths, &adminpb.ExtendAuthorityOrderHoldRequest{}},
		"notice":   {recordTargetNoticePaths, &adminpb.RecordAuthorityTargetNoticeRequest{}},
		"revoke":   {revokeAuthorityOrderPaths, &adminpb.RevokeAuthorityOrderRequest{}},
		"measure":  {createMeasurePaths(violationPaths("Violation", "warning.violation")), &adminpb.CreateMeasureRequest{}},
		"list":     {listMeasuresPaths, &adminpb.ListMeasuresRequest{}},
	} {
		if missing := rpc.CheckFieldPaths(c.req.ProtoReflect().Descriptor(), c.paths); len(missing) > 0 {
			t.Errorf("%s：不存在的路徑 %v", name, missing)
		}
	}
}

func TestAuthorityOrderCarriesTheProductsWithMissingEvidence(t *testing.T) {
	o := authorityFixture(false)
	if got := toAuthorityOrder(o).GetMissingEvidenceProductIds(); len(got) != 0 {
		t.Fatalf("沒有缺漏時是空的：%v", got)
	}
	o.MissingEvidenceProductIDs = []string{"p-1", "p-2"}
	if got := toAuthorityOrder(o).GetMissingEvidenceProductIds(); len(got) != 2 || got[0] != "p-1" || got[1] != "p-2" {
		t.Fatalf("缺漏的商品要逐筆帶出：%v", got)
	}
}

func TestAuthorityOrderCarriesDueCoverageAndNotice(t *testing.T) {
	open := toAuthorityOrder(authorityFixture(false))
	if open.GetState() != adminpb.AuthorityOrderState_AUTHORITY_ORDER_STATE_OPEN || !open.GetDeadline().GetStartTime().AsTime().Equal(governanceNow) ||
		!open.GetDeadline().GetDueTime().AsTime().Equal(governanceNow.Add(72*time.Hour)) || !open.GetCanComplete() || !open.GetCanExtendHold() ||
		open.GetEtag() != "3" || !open.GetHoldActive() || open.GetHoldUntil() == nil || open.GetCompleteTime() != nil {
		t.Fatalf("open=%v", open)
	}
	first, second := open.GetTargets()[0], open.GetTargets()[1]
	if first.GetAccountId() != idfixture.Account(5).String() || first.GetStoreId() != idfixture.Store(12).String() || first.GetStoreName() != "範例小農" || len(first.GetCoveredStores()) != 1 ||
		first.GetCoveredStores()[0].GetCoverage() != adminpb.AuthorityStoreCoverage_AUTHORITY_STORE_COVERAGE_HELD || first.GetNoSellerData() || first.GetClearingStartedBeforeRegistration() || first.GetNotice() != nil {
		t.Fatalf("first=%v", first)
	}
	if !second.GetNoSellerData() || !second.GetClearingStartedBeforeRegistration() || second.GetStoreId() != "" || len(second.GetCoveredStores()) != 0 {
		t.Fatalf("second=%v", second)
	}
	if len(open.GetHoldExtensions()) != 1 || open.GetHoldExtensions()[0].GetReason() != "訴訟" || open.GetHoldExtensions()[0].GetCause() != adminpb.AuthorityHoldExtensionCause_AUTHORITY_HOLD_EXTENSION_CAUSE_ADMIN {
		t.Fatalf("extensions=%v", open.GetHoldExtensions())
	}
	done := toAuthorityOrder(authorityFixture(true))
	n := done.GetTargets()[0].GetNotice()
	if done.GetDeadline() != nil || done.GetCanComplete() || !done.GetCanExtendHold() || done.GetResolutionSummary() != "已回覆" || done.GetCompletedByAdminId() != idfixture.Admin(8).String() ||
		n.GetKind() != adminpb.AuthorityTargetNoticeKind_AUTHORITY_TARGET_NOTICE_KIND_WITHHELD || n.GetRecheckDate().GetDay() != 20 || n.GetRecordedByAdminId() != idfixture.Admin(8).String() {
		t.Fatalf("done=%v", done)
	}
}

func TestCreateAuthorityOrderParsesTargetsAndRequestID(t *testing.T) {
	m := &authorityModule{order: authorityFixture(false)}
	h := newTestAdmin(t, m)
	req := uuid.NewV4()
	due := governanceNow.Add(5 * 24 * time.Hour)
	_, err := h.CreateAuthorityOrder(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.CreateAuthorityOrderRequest{
		Agency: "衛生局", DocumentNo: "字第 1 號", ReceiveTime: timestamppb.New(governanceNow), Kind: adminpb.AuthorityOrderKind_AUTHORITY_ORDER_KIND_RESTRICT_PRODUCT, Summary: "下架",
		Targets: []*adminpb.AuthorityOrderTarget{{AccountId: idfixture.Account(5).String(), StoreId: idfixture.Store(12).String(), ProductIds: []string{"p1"}}, {AccountId: idfixture.Account(6).String()}}, DueTime: timestamppb.New(due), RequestId: req.String(),
	}))
	if err != nil {
		t.Fatal(err)
	}
	in := m.create
	if in.AdminID != idfixture.Admin(42) || in.Kind != moderation.AuthorityRestrictProduct || in.Agency != "衛生局" || !in.ReceivedAt.Equal(governanceNow) || in.DueAt == nil || !in.DueAt.Equal(due) || in.RequestID == nil || *in.RequestID != req ||
		len(in.Targets) != 2 || in.Targets[0].AccountID != idfixture.Account(5) || in.Targets[0].StoreID == nil || *in.Targets[0].StoreID != idfixture.Store(12) || in.Targets[1].StoreID != nil || in.Targets[1].AccountID != idfixture.Account(6) {
		t.Fatalf("in=%+v", in)
	}
	calls := m.calls
	for name, r := range map[string]*adminpb.CreateAuthorityOrderRequest{
		"帳號不是數字":              {Targets: []*adminpb.AuthorityOrderTarget{{AccountId: "x"}}},
		"店家不是數字":              {Targets: []*adminpb.AuthorityOrderTarget{{AccountId: idfixture.Account(1).String(), StoreId: "x"}}},
		"request_id 不是 UUID":  {RequestId: "x"},
		"request_id 是 UUIDv7": {RequestId: uuid.NewV7().String()},
	} {
		_, err := h.CreateAuthorityOrder(adminCtx(idfixture.Admin(42)), connect.NewRequest(r))
		t.Run(name, func(t *testing.T) { wantInvalidArgument(t, err) })
	}
	if m.calls != calls {
		t.Fatal("格式不對的請求不得呼叫模組")
	}
	if _, err := h.CreateAuthorityOrder(context.Background(), connect.NewRequest(&adminpb.CreateAuthorityOrderRequest{})); err == nil || m.calls != calls {
		t.Fatal("不是管理員不得呼叫模組")
	}
}

func TestCreateAuthorityOrderMapsCatalogErrorsToTargetProductIDs(t *testing.T) {
	bad := uuid.NewV7()
	for name, cause := range map[string]error{
		"unknown product":   &catalog.TakedownContentError{Kind: contentkind.Product, ID: bad},
		"unavailable image": &catalog.EvidenceImageUnavailableError{ContentID: bad},
	} {
		t.Run(name, func(t *testing.T) {
			m := &authorityModule{err: &moderation.AuthorityOrderTargetEventError{TargetPosition: 1, Err: fmt.Errorf("synchronous subscriber: %w", cause)}}
			h := newTestAdmin(t, m)
			req := &adminpb.CreateAuthorityOrderRequest{
				Targets: []*adminpb.AuthorityOrderTarget{
					{AccountId: idfixture.Account(5).String(), ProductIds: []string{bad.String()}},
					{AccountId: idfixture.Account(6).String(), ProductIds: []string{bad.String()}},
				},
			}
			var logs strings.Builder
			wrapped := rpc.NewInterceptor(slog.New(slog.NewTextHandler(&logs, nil))).WrapUnary(func(ctx context.Context, _ connect.AnyRequest) (connect.AnyResponse, error) {
				return h.CreateAuthorityOrder(ctx, connect.NewRequest(req))
			})
			_, err := wrapped(adminCtx(idfixture.Admin(42)), fakeRequest{procedure: moderationv1connect.ModerationAdminServiceCreateAuthorityOrderProcedure, msg: req})
			if connect.CodeOf(err) != connect.CodeInvalidArgument {
				t.Fatalf("code=%s, err=%v, want invalid_argument", connect.CodeOf(err), err)
			}
			if fields := reportErrFields(t, err); !slices.Equal(fields, []string{"targets[1].product_ids"}) {
				t.Fatalf("fields=%v, want targets[1].product_ids", fields)
			}
		})
	}
}

func TestAuthorityFieldErrorsPointToRequestPaths(t *testing.T) {
	m := &authorityModule{order: authorityFixture(false)}
	h := newTestAdmin(t, m)
	id := uuid.NewV7().String()
	type call func(ctx context.Context) error
	cases := []struct {
		procedure string
		call      call
		req       proto.Message
		fields    map[string]string
	}{
		{moderationv1connect.ModerationAdminServiceCreateAuthorityOrderProcedure, func(ctx context.Context) error {
			_, err := h.CreateAuthorityOrder(ctx, connect.NewRequest(&adminpb.CreateAuthorityOrderRequest{}))
			return err
		}, &adminpb.CreateAuthorityOrderRequest{}, map[string]string{
			"Agency": "agency", "DocumentNo": "document_no", "ReceivedAt": "receive_time", "Kind": "kind", "Summary": "summary", "DueAt": "due_time", "RequestID": "request_id",
			"Targets": "targets", "Targets[0].AccountID": "targets[0].account_id", "Targets[1].StoreID": "targets[1].store_id", "Targets[2].ProductIDs": "targets[2].product_ids",
		}},
		{moderationv1connect.ModerationAdminServiceCompleteAuthorityOrderProcedure, func(ctx context.Context) error {
			_, err := h.CompleteAuthorityOrder(ctx, connect.NewRequest(&adminpb.CompleteAuthorityOrderRequest{Id: id, Etag: "1"}))
			return err
		}, &adminpb.CompleteAuthorityOrderRequest{}, map[string]string{
			"ResolutionSummary": "resolution_summary", "ProvideTime": "provide_time", "TargetNotices": "target_notices", "TargetNotices[1]": "target_notices[1]",
			"TargetNotices[1].Notice.Kind": "target_notices[1].notice.kind", "TargetNotices[0].Notice.NotifiedAt": "target_notices[0].notice.notify_time",
			"TargetNotices[0].Notice.RecheckOn": "target_notices[0].notice.recheck_date", "TargetNotices[0].Notice.Note": "target_notices[0].notice.note",
		}},
		{moderationv1connect.ModerationAdminServiceExtendAuthorityOrderHoldProcedure, func(ctx context.Context) error {
			_, err := h.ExtendAuthorityOrderHold(ctx, connect.NewRequest(&adminpb.ExtendAuthorityOrderHoldRequest{Id: id, Etag: "1", HoldUntil: timestamppb.New(governanceNow)}))
			return err
		}, &adminpb.ExtendAuthorityOrderHoldRequest{}, map[string]string{"Reason": "reason", "HoldUntil": "hold_until"}},
		{moderationv1connect.ModerationAdminServiceRecordAuthorityTargetNoticeProcedure, func(ctx context.Context) error {
			_, err := h.RecordAuthorityTargetNotice(ctx, connect.NewRequest(&adminpb.RecordAuthorityTargetNoticeRequest{Id: id, Etag: "1"}))
			return err
		}, &adminpb.RecordAuthorityTargetNoticeRequest{}, map[string]string{
			"TargetPosition": "target_position", "Notice.Kind": "notice.kind", "Notice.RecheckOn": "notice.recheck_date", "Notice.NotifiedAt": "notice.notify_time", "Notice.Note": "notice.note",
		}},
	}
	for _, c := range cases {
		for module, path := range c.fields {
			m.err = apperr.DeveloperOnly(apperr.KindInvalidInput, "x").On(module)
			var logs strings.Builder
			wrapped := rpc.NewInterceptor(slog.New(slog.NewTextHandler(&logs, nil))).WrapUnary(func(ctx context.Context, _ connect.AnyRequest) (connect.AnyResponse, error) {
				return nil, c.call(ctx)
			})
			_, err := wrapped(adminCtx(idfixture.Admin(42)), fakeRequest{procedure: c.procedure, msg: c.req})
			if got := reportErrFields(t, err); !slices.Equal(got, []string{path}) || strings.Contains(logs.String(), "rpc.field_unmapped") {
				t.Errorf("%s %s：BadRequest 的欄位 %v，要 [%s]；log=%s", c.procedure, module, got, path, logs.String())
			}
		}
	}
}

func TestAuthorityCommandsRequireEtagAndConvertNotices(t *testing.T) {
	m := &authorityModule{order: authorityFixture(true)}
	h := newTestAdmin(t, m)
	id := ids.New[ids.AuthorityOrderID](uuid.NewV7)
	at := governanceNow.Add(-time.Hour)
	provide := governanceNow.Add(-2 * time.Hour)
	_, err := h.CompleteAuthorityOrder(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.CompleteAuthorityOrderRequest{
		Id: id.String(), ResolutionSummary: "已回覆", Etag: "3", ProvideTime: timestamppb.New(provide),
		TargetNotices: []*adminpb.TargetNoticeInput{
			{TargetPosition: 0, Notice: &adminpb.AuthorityTargetNotice{Kind: adminpb.AuthorityTargetNoticeKind_AUTHORITY_TARGET_NOTICE_KIND_NOTIFIED, NotifyTime: timestamppb.New(at), Note: "電話"}},
			{TargetPosition: 1, Notice: &adminpb.AuthorityTargetNotice{Kind: adminpb.AuthorityTargetNoticeKind_AUTHORITY_TARGET_NOTICE_KIND_WITHHELD, RecheckDate: &date.Date{Year: 2026, Month: 10, Day: 30}}},
			{TargetPosition: 2, Notice: &adminpb.AuthorityTargetNotice{Kind: adminpb.AuthorityTargetNoticeKind_AUTHORITY_TARGET_NOTICE_KIND_WITHHELD, RecheckDate: &date.Date{Year: 2026, Month: 2, Day: 30}}},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	c := m.complete
	if c.ID != id || c.AdminID != idfixture.Admin(42) || c.ExpectedVersion != 3 || c.ResolutionSummary != "已回覆" || c.ProvideTime == nil || !c.ProvideTime.Equal(provide) || len(c.TargetNotices) != 3 ||
		c.TargetNotices[0].Notice.Kind != moderation.AuthorityNoticeNotified || !c.TargetNotices[0].Notice.NotifiedAt.Equal(at) || c.TargetNotices[0].Notice.Note != "電話" ||
		c.TargetNotices[1].Notice.RecheckOn == nil || !c.TargetNotices[1].Notice.RecheckOn.Equal(time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC)) ||
		c.TargetNotices[2].Position != 2 || c.TargetNotices[2].Notice.RecheckOn == nil || !c.TargetNotices[2].Notice.RecheckOn.IsZero() {
		t.Fatalf("complete=%+v", c)
	}
	until := governanceNow.Add(400 * 24 * time.Hour)
	if _, err := h.ExtendAuthorityOrderHold(adminCtx(idfixture.Admin(43)), connect.NewRequest(&adminpb.ExtendAuthorityOrderHoldRequest{Id: id.String(), Etag: "3", HoldUntil: timestamppb.New(until), Reason: "訴訟"})); err != nil {
		t.Fatal(err)
	}
	if e := m.extend; e.AdminID != idfixture.Admin(43) || e.ExpectedVersion != 3 || !e.HoldUntil.Equal(until) || e.Reason != "訴訟" {
		t.Fatalf("extend=%+v", e)
	}
	if _, err := h.RecordAuthorityTargetNotice(adminCtx(idfixture.Admin(44)), connect.NewRequest(&adminpb.RecordAuthorityTargetNoticeRequest{
		Id: id.String(), Etag: "3", TargetPosition: 1, Notice: &adminpb.AuthorityTargetNotice{Kind: adminpb.AuthorityTargetNoticeKind_AUTHORITY_TARGET_NOTICE_KIND_NOTIFIED, NotifyTime: timestamppb.New(at)},
	})); err != nil {
		t.Fatal(err)
	}
	if n := m.notice; n.AdminID != idfixture.Admin(44) || n.Position != 1 || n.ExpectedVersion != 3 || n.Notice.Kind != moderation.AuthorityNoticeNotified {
		t.Fatalf("notice=%+v", n)
	}
	calls := m.calls
	for name, call := range map[string]func() error{
		"完成沒有 etag": func() error {
			_, err := h.CompleteAuthorityOrder(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.CompleteAuthorityOrderRequest{Id: id.String()}))
			return err
		},
		"延長沒有 etag": func() error {
			_, err := h.ExtendAuthorityOrderHold(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.ExtendAuthorityOrderHoldRequest{Id: id.String(), HoldUntil: timestamppb.New(until)}))
			return err
		},
		"延長沒有 hold_until": func() error {
			_, err := h.ExtendAuthorityOrderHold(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.ExtendAuthorityOrderHoldRequest{Id: id.String(), Etag: "1"}))
			return err
		},
		"記下告知沒有 etag": func() error {
			_, err := h.RecordAuthorityTargetNotice(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.RecordAuthorityTargetNoticeRequest{Id: id.String()}))
			return err
		},
		"id 不是 UUID": func() error {
			_, err := h.GetAuthorityOrder(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.GetAuthorityOrderRequest{Id: "x"}))
			return err
		},
	} {
		t.Run(name, func(t *testing.T) { wantInvalidArgument(t, call()) })
	}
	if m.calls != calls {
		t.Fatal("格式不對的請求不得呼叫模組")
	}
}

func TestListAuthorityOrdersBindsThePageTokenToTheFilter(t *testing.T) {
	cursor := &moderation.AuthorityCursor{At: governanceNow, ID: ids.New[ids.AuthorityOrderID](uuid.NewV7)}
	m := &authorityModule{page: moderation.AdminAuthorityOrderPage{Items: []moderation.AdminAuthorityOrder{authorityFixture(false)}, Next: cursor}}
	h := newTestAdmin(t, m)
	req := &adminpb.ListAuthorityOrdersRequest{PageSize: 2, State: adminpb.AuthorityOrderState_AUTHORITY_ORDER_STATE_OPEN, AccountId: idfixture.Account(5).String()}
	got, err := h.ListAuthorityOrders(adminCtx(idfixture.Admin(1)), connect.NewRequest(req))
	if err != nil {
		t.Fatal(err)
	}
	if m.list.PageSize != 2 || m.list.After != nil || m.list.AccountID != idfixture.Account(5) || m.list.State == nil || *m.list.State != moderation.AuthorityStateOpen || len(got.Msg.GetOrders()) != 1 || got.Msg.GetNextPageToken() == "" {
		t.Fatalf("list=%+v", m.list)
	}
	req.PageToken = got.Msg.GetNextPageToken()
	if _, err := h.ListAuthorityOrders(adminCtx(idfixture.Admin(1)), connect.NewRequest(req)); err != nil || m.list.After == nil || *m.list.After != *cursor {
		t.Fatalf("after=%+v err=%v", m.list.After, err)
	}
	for name, mutate := range map[string]func(*adminpb.ListAuthorityOrdersRequest){
		"換狀態": func(r *adminpb.ListAuthorityOrdersRequest) {
			r.State = adminpb.AuthorityOrderState_AUTHORITY_ORDER_STATE_COMPLETED
		},
		"換帳號": func(r *adminpb.ListAuthorityOrdersRequest) { r.AccountId = "6" },
	} {
		changed := proto.Clone(req).(*adminpb.ListAuthorityOrdersRequest)
		mutate(changed)
		_, err := h.ListAuthorityOrders(adminCtx(idfixture.Admin(1)), connect.NewRequest(changed))
		t.Run(name, func(t *testing.T) { wantInvalidArgument(t, err) })
	}
}

func TestCreateMeasureCarriesTheSourceAuthorityOrders(t *testing.T) {
	m := &measureCapture{}
	h := newTestAdmin(t, m)
	order, cited := ids.New[ids.AuthorityOrderID](uuid.NewV7), ids.New[ids.AuthorityOrderID](uuid.NewV7)
	_, _ = h.CreateMeasure(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.CreateMeasureRequest{
		Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Statement: "x", Note: "n", SourceAuthorityOrderId: order.String(),
		Measure: &adminpb.CreateMeasureRequest_Warning{Warning: &adminpb.WarningInput{Violation: &adminpb.ViolationBasis{
			Finding: &adminpb.NewFinding{SourceAuthorityOrderIds: []string{cited.String()}},
		}}},
	}))
	if m.in.SourceAuthorityOrderID == nil || *m.in.SourceAuthorityOrderID != order || m.in.Violation == nil || len(m.in.Violation.Finding.SourceAuthorityOrderIDs) != 1 || m.in.Violation.Finding.SourceAuthorityOrderIDs[0] != cited {
		t.Fatalf("in=%+v", m.in)
	}
	for name, r := range map[string]*adminpb.CreateMeasureRequest{
		"來函不是 UUID": {Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, SourceAuthorityOrderId: "x"},
		"引用的來函不是 UUID": {Subject: &adminpb.CreateMeasureRequest_StoreId{StoreId: idfixture.Store(12).String()}, Measure: &adminpb.CreateMeasureRequest_Warning{Warning: &adminpb.WarningInput{Violation: &adminpb.ViolationBasis{
			Finding: &adminpb.NewFinding{SourceAuthorityOrderIds: []string{"x"}}}}}},
	} {
		_, err := h.CreateMeasure(adminCtx(idfixture.Admin(42)), connect.NewRequest(r))
		t.Run(name, func(t *testing.T) { wantInvalidArgument(t, err) })
	}
	list := &adminpb.ListMeasuresRequest{SourceAuthorityOrderId: order.String()}
	if _, err := h.ListMeasures(adminCtx(idfixture.Admin(42)), connect.NewRequest(list)); err != nil || m.list.SourceAuthorityOrderID == nil || *m.list.SourceAuthorityOrderID != order {
		t.Fatalf("list=%+v err=%v", m.list, err)
	}
	_, err := h.ListMeasures(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.ListMeasuresRequest{SourceAuthorityOrderId: "x"}))
	wantInvalidArgument(t, err)
}

type measureCapture struct {
	Sanctions
	in   moderation.CreateMeasureInput
	list moderation.AdminMeasureListInput
}

func (m *measureCapture) CreateMeasure(_ context.Context, in moderation.CreateMeasureInput) (moderation.CreateMeasureResult, error) {
	m.in = in
	return moderation.CreateMeasureResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "stop")
}

func (m *measureCapture) AdminMeasures(_ context.Context, in moderation.AdminMeasureListInput) (moderation.MeasurePage, error) {
	m.list = in
	return moderation.MeasurePage{}, nil
}

func TestListMeasuresPageTokenIsBoundToTheSourceAuthorityOrder(t *testing.T) {
	m := &measureCapture{}
	h := newTestAdmin(t, m)
	order := uuid.NewV7()
	scope := rpc.FilterScope(moderationv1connect.ModerationAdminServiceListMeasuresProcedure, "", "", "MEASURE_STATE_UNSPECIFIED",
		"MEASURE_BASIS_UNSPECIFIED", "MEASURE_REQUEST_STATE_UNSPECIFIED", "MEASURE_REQUEST_KIND_UNSPECIFIED", "false", order.String(), "", "ACTOR_KIND_UNSPECIFIED")
	token := rpc.TokenFor(scope, &moderation.MeasureCursor{SortAt: governanceNow, ID: ids.New[ids.MeasureID](uuid.NewV7)})
	if _, err := h.ListMeasures(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListMeasuresRequest{PageToken: token, SourceAuthorityOrderId: order.String()})); err != nil || m.list.After == nil {
		t.Fatalf("同一組篩選可以沿用：%v", err)
	}
	_, err := h.ListMeasures(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListMeasuresRequest{PageToken: token, SourceAuthorityOrderId: uuid.NewV7().String()}))
	wantInvalidArgument(t, err)
}

func TestAuthorityOrderCarriesRevocationAndServerDerivedAvailability(t *testing.T) {
	o := authorityFixture(true)
	o.Targets[0].Stores[0].CanCreateMeasure, o.Targets[0].Stores[0].CanCreateTermination = false, true
	got := toAuthorityOrder(o)
	if got.GetCanRevoke() || len(got.GetRevokeUnavailabilities()) != 1 ||
		got.GetRevokeUnavailabilities()[0].GetReason() != adminpb.AuthorityOrderUnavailableReason_AUTHORITY_ORDER_UNAVAILABLE_REASON_COMPLETED ||
		got.GetRevokeUnavailabilities()[0].GetMessage().GetMessage() != "這筆來函已完成。" {
		t.Fatalf("已完成的來函不能撤銷：%v", got.GetRevokeUnavailabilities())
	}
	first, second := got.GetTargets()[0], got.GetTargets()[1]
	if !first.GetCanRecordNotice() || len(first.GetRecordNoticeUnavailabilities()) != 0 {
		t.Fatalf("暫不告知的對象可以記下告知：%v", first)
	}
	if second.GetCanRecordNotice() || second.GetRecordNoticeUnavailabilities()[0].GetReason() != adminpb.AuthorityOrderUnavailableReason_AUTHORITY_ORDER_UNAVAILABLE_REASON_NOTICE_NOT_WITHHELD {
		t.Fatalf("沒有暫不告知的對象不能記下告知：%v", second)
	}
	if st := first.GetCoveredStores()[0]; st.GetCanCreateMeasure() || !st.GetCanCreateTermination() {
		t.Fatalf("每家店的建立措施入口：%v", st)
	}

	revoked := authorityFixture(false)
	revoked.Deadline = nil
	at := governanceNow.Add(time.Hour)
	revoked.Revoked = &moderation.AuthorityRevocation{At: at, AdminID: idfixture.Admin(9), Reason: "登記錯誤"}
	revoked.Availability = revoked.AuthorityOrder.Availability()
	r := toAuthorityOrder(revoked)
	if r.GetState() != adminpb.AuthorityOrderState_AUTHORITY_ORDER_STATE_REVOKED || r.GetDeadline() != nil || r.GetRevokeReason() != "登記錯誤" ||
		r.GetRevokedByAdminId() != idfixture.Admin(9).String() || !r.GetRevokeTime().AsTime().Equal(at) || r.GetCanComplete() || r.GetCanExtendHold() || r.GetCanRevoke() {
		t.Fatalf("revoked=%v", r)
	}

	m := &authorityModule{order: authorityFixture(false)}
	h := newTestAdmin(t, m)
	id := m.order.ID.String()
	resp, err := h.RevokeAuthorityOrder(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.RevokeAuthorityOrderRequest{Id: id, Etag: "3", Reason: "登記錯誤"}))
	if err != nil {
		t.Fatal(err)
	}
	if v := m.revoke; v.AdminID != idfixture.Admin(42) || v.ExpectedVersion != 3 || v.Reason != "登記錯誤" || v.ID != m.order.ID || !resp.Msg.GetAlreadyRevoked() {
		t.Fatalf("revoke=%+v resp=%v", v, resp.Msg)
	}
	calls := m.calls
	_, err = h.RevokeAuthorityOrder(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.RevokeAuthorityOrderRequest{Id: id, Reason: "x"}))
	wantInvalidArgument(t, err)
	if m.calls != calls {
		t.Fatal("沒有 etag 不呼叫模組")
	}
}
