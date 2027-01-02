package reviewqueue

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/reviewqueue/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/reviewqueue/v1/reviewqueuev1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	rq "github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var now = time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC)

type fakeLister struct {
	items []rq.Item
	calls []call
	err   error
}

type call struct {
	now   time.Time
	kinds []rq.Kind
	after *rq.Cursor
	limit int32
}

func order(a, b rq.Item) int {
	return cmp.Or(a.Due.Compare(b.Due), a.Start.Compare(b.Start), strings.Compare(string(a.Kind), string(b.Kind)), strings.Compare(a.ItemID, b.ItemID))
}

func (f *fakeLister) List(_ context.Context, at time.Time, kinds []rq.Kind, after *rq.Cursor, limit int32) ([]rq.Item, error) {
	f.calls = append(f.calls, call{at, slices.Clone(kinds), after, limit})
	if f.err != nil {
		return nil, f.err
	}
	var out []rq.Item
	for _, it := range slices.SortedFunc(slices.Values(f.items), order) {
		if !slices.Contains(kinds, it.Kind) {
			continue
		}
		if after != nil && order(it, rq.Item{Due: after.Due, Start: after.Start, Kind: after.Kind, ItemID: after.ID}) <= 0 {
			continue
		}
		if int32(len(out)) < limit {
			out = append(out, it)
		}
	}
	return out, nil
}

func caseItem(id string, due time.Time) rq.Item {
	c := ids.New[ids.CaseID](uuid.NewV7)
	return rq.Item{Kind: rq.ModerationCase, ItemID: id, CaseID: &c, Start: due.Add(-24 * time.Hour), Due: due}
}

type fakeNames struct {
	names map[ids.StoreID]string
	calls [][]ids.StoreID
}

func (f *fakeNames) StoreNames(_ context.Context, list []ids.StoreID) (map[ids.StoreID]string, error) {
	f.calls = append(f.calls, slices.Clone(list))
	return f.names, nil
}

type fakeMismatches struct {
	found map[ids.PaymentOrderID]payment.EarningsMismatch
	calls [][]ids.PaymentOrderID
}

func (f *fakeMismatches) EarningsMismatchAmounts(_ context.Context, ids []ids.PaymentOrderID) (map[ids.PaymentOrderID]payment.EarningsMismatch, error) {
	f.calls = append(f.calls, slices.Clone(ids))
	return f.found, nil
}

func TestEarningsMismatchItemsCarryTheRecordedAndExpectedAmounts(t *testing.T) {
	found, gone := ids.New[ids.PaymentOrderID](uuid.NewV7), ids.New[ids.PaymentOrderID](uuid.NewV7)
	store := idfixture.Store(1)
	found1, found2 := "PO-1", "PO-2"
	f := &fakeLister{items: []rq.Item{
		{Kind: rq.PaymentEarningsMismatch, ItemID: found.String(), StoreID: &store, OrderNo: &found1, Start: now, Due: now.Add(24 * time.Hour)},
		{Kind: rq.PaymentEarningsMismatch, ItemID: gone.String(), StoreID: &store, OrderNo: &found2, Start: now, Due: now.Add(25 * time.Hour)},
	}}
	mismatches := &fakeMismatches{found: map[ids.PaymentOrderID]payment.EarningsMismatch{found: {Recorded: 90, Expected: -10, Currency: "TWD"}}}
	h := NewAdmin(f, &fakeNames{}, mismatches, func() time.Time { return now })
	resp, err := list(t, h, asOwner, &adminpb.ListReviewQueueRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(mismatches.calls) != 1 || !slices.Equal(mismatches.calls[0], []ids.PaymentOrderID{found, gone}) {
		t.Fatalf("查詢=%v", mismatches.calls)
	}
	first, second := resp.Items[0].GetPaymentEarningsMismatch(), resp.Items[1].GetPaymentEarningsMismatch()
	if first.GetOrderNo() != "PO-1" || first.GetRecordedAmount().GetUnits() != 90 || first.GetExpectedAmount().GetUnits() != -10 || first.GetRecordedAmount().GetCurrencyCode() != "TWD" {
		t.Errorf("first=%v", first)
	}
	if second.GetOrderNo() != "PO-2" || second.GetRecordedAmount() != nil || second.GetExpectedAmount() != nil {
		t.Errorf("讀取之間已結案的項目不帶金額：%v", second)
	}
}

func newAdmin(f *fakeLister) *Admin {
	return NewAdmin(f, &fakeNames{}, &fakeMismatches{}, func() time.Time { return now })
}

func TestStoreNamesAreFilledForItemsWithoutOne(t *testing.T) {
	s1, s2 := idfixture.Store(1), idfixture.Store(2)
	f := &fakeLister{items: []rq.Item{
		{Kind: rq.PaymentAccountCreateFailed, ItemID: "1", StoreID: &s1, Start: now, Due: now.Add(24 * time.Hour)},
		{Kind: rq.PaymentAccountCreateFailed, ItemID: "2", StoreID: &s2, StoreName: "已有店名", Start: now, Due: now.Add(25 * time.Hour)},
	}}
	names := &fakeNames{names: map[ids.StoreID]string{idfixture.Store(1): "收款店", idfixture.Store(2): "不該用到"}}
	h := NewAdmin(f, names, &fakeMismatches{}, func() time.Time { return now })
	resp, err := list(t, h, asOwner, &adminpb.ListReviewQueueRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Items) != 2 || resp.Items[0].GetStoreName() != "收款店" || resp.Items[1].GetStoreName() != "已有店名" {
		t.Fatalf("items=%v", resp.Items)
	}
	if len(names.calls) != 1 || !slices.Equal(names.calls[0], []ids.StoreID{idfixture.Store(1)}) {
		t.Fatalf("店名查詢=%v", names.calls)
	}
}

const (
	asOwner   = "owner"
	asNoRole  = "norole"
	asAccount = "account"
	asNobody  = ""
)

func list(t *testing.T, h *Admin, who string, req *adminpb.ListReviewQueueRequest) (*adminpb.ListReviewQueueResponse, error) {
	t.Helper()
	mux := http.NewServeMux()
	path, handler := reviewqueuev1connect.NewReviewQueueAdminServiceHandler(h, connect.WithInterceptors(rpc.NewInterceptor(slog.New(slog.DiscardHandler))))
	mux.Handle(path, handler)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		switch r.Header.Get("X-Test-Caller") {
		case asOwner:
			ctx = rpc.WithPrincipal(ctx, identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(7), AdminRoles: []adminperm.Role{adminperm.RoleOwner}})
		case asNoRole:
			ctx = rpc.WithPrincipal(ctx, identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(8)})
		case asAccount:
			ctx = rpc.WithPrincipal(ctx, identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(1)})
		}
		mux.ServeHTTP(w, r.WithContext(ctx))
	}))
	defer srv.Close()
	client := reviewqueuev1connect.NewReviewQueueAdminServiceClient(srv.Client(), srv.URL)
	r := connect.NewRequest(req)
	r.Header().Set("X-Test-Caller", who)
	resp, err := client.ListReviewQueue(context.Background(), r)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func wantInvalid(t *testing.T, label string, err error) {
	t.Helper()
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("%s：%v 不是 INVALID_ARGUMENT", label, err)
	}
}

func TestKindsAreOneToOneWithTheContract(t *testing.T) {
	if got := rpc.EnumMismatches[adminpb.ReviewQueueItemKind](rq.Kinds()); len(got) != 0 {
		t.Errorf("模組的種類與 ReviewQueueItemKind 對不上：%v", got)
	}
	var fromProto []rq.Kind
	vs := adminpb.ReviewQueueItemKind(0).Descriptor().Values()
	for i := range vs.Len() {
		if k := rpc.EnumFromProto[rq.Kind](adminpb.ReviewQueueItemKind(vs.Get(i).Number())); k != "" {
			fromProto = append(fromProto, k)
		}
	}
	slices.Sort(fromProto)
	all := rq.Kinds()
	slices.Sort(all)
	if !slices.Equal(fromProto, all) {
		t.Errorf("proto %v，模組 %v", fromProto, all)
	}
	if len(all) != 17 {
		t.Errorf("種類 %d 個，預期 17 個", len(all))
	}
	wantPerm := map[rq.Kind]adminperm.Permission{
		rq.CaseInquiryOverdue:         adminperm.ModerationCaseInquiriesList,
		rq.AuthorityOrder:             adminperm.ModerationAuthorityOrdersList,
		rq.AuthorityTargetNotice:      adminperm.ModerationAuthorityOrdersList,
		rq.MeasureAppeal:              adminperm.ModerationMeasuresList,
		rq.MeasureLiftRequest:         adminperm.ModerationMeasuresList,
		rq.MeasureReview:              adminperm.ModerationMeasuresList,
		rq.KYCApplication:             adminperm.SellerKYCApplicationsList,
		rq.PaymentAccountCreateFailed: adminperm.PaymentAccountsGet,
		rq.PaymentAccountPurgeStuck:   adminperm.PaymentAccountsGet,
		rq.SharedBankAccount:          adminperm.ModerationMeasuresList,
		rq.ModerationCase:             adminperm.ModerationCasesList,
		rq.ContentMatch:               adminperm.ModerationMeasuresList,
		rq.PaymentRefundNeedsAction:   adminperm.PaymentRefundsList,
		rq.PaymentRefundDuplicate:     adminperm.PaymentRefundDuplicatesList,

		rq.PaymentDisputeNeedsAssignment: adminperm.PaymentDisputesList,
		rq.PaymentDisputeDebitUnreadable: adminperm.PaymentDisputesList,
		rq.PaymentEarningsMismatch:       adminperm.PaymentSettlementsList,
	}
	for _, k := range rq.Kinds() {
		perm, ok := kindPermissions[k]
		if !ok {
			t.Errorf("%s 沒有對應的讀取權限", k)
			continue
		}
		if !adminperm.InCatalog(perm) {
			t.Errorf("%s 對應 %q：不在目錄裡", k, perm)
		}
		if perm != wantPerm[k] {
			t.Errorf("%s 對應 %q，期望來源的讀取權限 %q", k, perm, wantPerm[k])
		}
	}
	if len(kindPermissions) != len(all) {
		t.Errorf("權限表 %d 項，種類 %d 個", len(kindPermissions), len(all))
	}
}

func TestPagesWalkAllItemsAndRequestOneExtraRow(t *testing.T) {
	f := &fakeLister{}
	for i := range 5 {
		f.items = append(f.items, caseItem(string(rune('a'+i)), now.Add(time.Duration(i)*time.Hour)))
	}
	h := newAdmin(f)
	who := asOwner
	var ids []string
	token := ""
	pages := 0
	for {
		resp, err := list(t, h, who, &adminpb.ListReviewQueueRequest{PageSize: 2, PageToken: token})
		if err != nil {
			t.Fatal(err)
		}
		pages++
		for _, it := range resp.Items {
			ids = append(ids, it.GetModerationCaseId())
		}
		if last := f.calls[len(f.calls)-1]; last.limit != 3 {
			t.Errorf("page_size 2 向模組要 %d 筆，預期 3（N＋1）", last.limit)
		}
		if resp.NextPageToken == "" {
			break
		}
		if len(resp.Items) != 2 {
			t.Errorf("有下一頁卻只有 %d 筆", len(resp.Items))
		}
		token = resp.NextPageToken
	}
	var want []string
	for _, it := range slices.SortedFunc(slices.Values(f.items), order) {
		want = append(want, it.CaseID.String())
	}
	if pages != 3 || !slices.Equal(ids, want) {
		t.Errorf("%d 頁，讀到 %v，預期 3 頁 %v", pages, ids, want)
	}
	one, err := list(t, h, who, &adminpb.ListReviewQueueRequest{PageSize: 5})
	if err != nil || len(one.Items) != 5 || one.NextPageToken != "" {
		t.Errorf("剛好 5 筆：%v %d 筆 token=%q", err, len(one.GetItems()), one.GetNextPageToken())
	}
	if f.calls[len(f.calls)-1].now != now {
		t.Errorf("now 不是注入的時鐘：%v", f.calls[len(f.calls)-1].now)
	}
}

func TestPageSizeDefaultsCapsAndRejectsNegative(t *testing.T) {
	for _, tt := range []struct {
		in   int32
		want int32
		bad  bool
	}{{0, 51, false}, {1, 2, false}, {100, 101, false}, {101, 101, false}, {100000, 101, false}, {-1, 0, true}} {
		f := &fakeLister{}
		_, err := list(t, newAdmin(f), asOwner, &adminpb.ListReviewQueueRequest{PageSize: tt.in})
		if tt.bad {
			wantInvalid(t, "page_size 負數", err)
			if len(f.calls) != 0 {
				t.Errorf("page_size %d 仍然呼叫了模組", tt.in)
			}
			continue
		}
		if err != nil || len(f.calls) != 1 || f.calls[0].limit != tt.want {
			t.Errorf("page_size %d：%v，向模組要 %v，預期 %d", tt.in, err, f.calls, tt.want)
		}
	}
}

func TestKindsRejectUnspecifiedAndUnknown(t *testing.T) {
	for name, tc := range map[string]struct {
		kinds []adminpb.ReviewQueueItemKind
		field string
	}{
		"UNSPECIFIED": {[]adminpb.ReviewQueueItemKind{adminpb.ReviewQueueItemKind_REVIEW_QUEUE_ITEM_KIND_UNSPECIFIED}, "kinds[0]"},
		"未知數字":        {[]adminpb.ReviewQueueItemKind{adminpb.ReviewQueueItemKind(99)}, "kinds[0]"},
		"負數":          {[]adminpb.ReviewQueueItemKind{adminpb.ReviewQueueItemKind(-1)}, "kinds[0]"},
		"有效的種類之間夾著未知的值": {[]adminpb.ReviewQueueItemKind{adminpb.ReviewQueueItemKind_REVIEW_QUEUE_ITEM_KIND_MODERATION_CASE, adminpb.ReviewQueueItemKind(20)}, "kinds[1]"},
		"有效的種類後面接著未指定":  {[]adminpb.ReviewQueueItemKind{adminpb.ReviewQueueItemKind_REVIEW_QUEUE_ITEM_KIND_KYC_APPLICATION, 0}, "kinds[1]"},
	} {
		f := &fakeLister{}
		_, err := list(t, newAdmin(f), asOwner, &adminpb.ListReviewQueueRequest{Kinds: tc.kinds})
		wantInvalid(t, name, err)
		if got := badRequestFields(err); !slices.Equal(got, []string{tc.field}) {
			t.Errorf("%s：BadRequest 的欄位 %v，要 [%s]", name, got, tc.field)
		}
		if len(f.calls) != 0 {
			t.Errorf("%s：仍然呼叫了模組", name)
		}
	}
	if missing := rpc.CheckFieldPaths((&adminpb.ListReviewQueueRequest{}).ProtoReflect().Descriptor(), kindsPaths); len(missing) > 0 {
		t.Errorf("kindsPaths 在請求訊息裡找不到：%v", missing)
	}
}

func badRequestFields(err error) []string {
	var out []string
	var ce *connect.Error
	if !errors.As(err, &ce) {
		return nil
	}
	for _, d := range ce.Details() {
		v, verr := d.Value()
		if verr != nil {
			continue
		}
		if br, ok := v.(*errdetails.BadRequest); ok {
			for _, fv := range br.GetFieldViolations() {
				out = append(out, fv.GetField())
			}
		}
	}
	return out
}

func TestPageTokenIsBoundToTheRequestedKinds(t *testing.T) {
	f := &fakeLister{}
	for i := range 4 {
		it := caseItem(string(rune('a'+i)), now.Add(time.Duration(i)*time.Hour))
		f.items = append(f.items, it)
	}
	h := newAdmin(f)
	who := asOwner
	k := adminpb.ReviewQueueItemKind_REVIEW_QUEUE_ITEM_KIND_MODERATION_CASE
	m := adminpb.ReviewQueueItemKind_REVIEW_QUEUE_ITEM_KIND_MEASURE_REVIEW
	first, err := list(t, h, who, &adminpb.ListReviewQueueRequest{PageSize: 2, Kinds: []adminpb.ReviewQueueItemKind{k, m}})
	if err != nil || first.NextPageToken == "" {
		t.Fatalf("第一頁：%v token=%q", err, first.GetNextPageToken())
	}
	tok := first.NextPageToken
	for name, kinds := range map[string][]adminpb.ReviewQueueItemKind{
		"少一種": {k}, "多一種": {k, m, adminpb.ReviewQueueItemKind_REVIEW_QUEUE_ITEM_KIND_KYC_APPLICATION}, "沒有篩選": nil, "換一種": {k, adminpb.ReviewQueueItemKind_REVIEW_QUEUE_ITEM_KIND_KYC_APPLICATION},
	} {
		_, err := list(t, h, who, &adminpb.ListReviewQueueRequest{PageSize: 2, PageToken: tok, Kinds: kinds})
		wantInvalid(t, "kinds "+name, err)
	}
	for name, kinds := range map[string][]adminpb.ReviewQueueItemKind{
		"順序不同": {m, k}, "重複": {m, k, k, m},
	} {
		if _, err := list(t, h, who, &adminpb.ListReviewQueueRequest{PageSize: 2, PageToken: tok, Kinds: kinds}); err != nil {
			t.Errorf("kinds %s：集合相同卻被拒絕：%v", name, err)
		}
	}
	for name, bad := range map[string]string{"亂碼": "not-a-token!", "截斷": tok[:len(tok)-6], "空白以外的短字串": "AAAA"} {
		_, err := list(t, h, who, &adminpb.ListReviewQueueRequest{PageToken: bad, Kinds: []adminpb.ReviewQueueItemKind{k, m}})
		wantInvalid(t, "壞 token "+name, err)
	}
	foreign := rpc.TokenFor(rpc.FilterScope("/other.Service/List", "MEASURE_REVIEW", "MODERATION_CASE"), rq.CursorOf(f.items[0]))
	_, err = list(t, h, who, &adminpb.ListReviewQueueRequest{PageToken: foreign, Kinds: []adminpb.ReviewQueueItemKind{k, m}})
	wantInvalid(t, "別的 procedure 的 token", err)
	invalid := rpc.TokenFor(rpc.FilterScope("/hawkr.admin.reviewqueue.v1.ReviewQueueAdminService/ListReviewQueue"), rq.Cursor{ID: "x"})
	_, err = list(t, h, who, &adminpb.ListReviewQueueRequest{PageToken: invalid})
	wantInvalid(t, "游標內容不合法", err)
}

func TestKindsAreIntersectedWithThePermissionsOfTheCaller(t *testing.T) {
	allowed := map[adminperm.Permission]bool{adminperm.ModerationMeasuresList: true, adminperm.SellerKYCApplicationsList: true}
	f := &fakeLister{}
	h := newAdmin(f)
	h.allows = func(_ identity.Principal, p adminperm.Permission) bool { return allowed[p] }
	who := asOwner
	kinds := func(ks ...adminpb.ReviewQueueItemKind) *adminpb.ListReviewQueueRequest {
		return &adminpb.ListReviewQueueRequest{Kinds: ks}
	}
	enum := func(k rq.Kind) adminpb.ReviewQueueItemKind { return rpc.EnumToProto[adminpb.ReviewQueueItemKind](k) }
	sorted := func(ks []rq.Kind) []rq.Kind { slices.Sort(ks); return ks }

	if _, err := list(t, h, who, kinds()); err != nil {
		t.Fatal(err)
	}
	want := []rq.Kind{rq.ContentMatch, rq.KYCApplication, rq.MeasureAppeal, rq.MeasureLiftRequest, rq.MeasureReview, rq.SharedBankAccount}
	if got := sorted(f.calls[0].kinds); !slices.Equal(got, want) {
		t.Errorf("空的 kinds 展開成 %v，預期有權的全部 %v", got, want)
	}
	f.calls = nil
	if _, err := list(t, h, who, kinds(enum(rq.ModerationCase), enum(rq.KYCApplication), enum(rq.CaseInquiryOverdue))); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 1 || !slices.Equal(f.calls[0].kinds, []rq.Kind{rq.KYCApplication}) {
		t.Errorf("請求 3 種、有權 1 種，向模組要 %v", f.calls)
	}
	f.calls = nil
	resp, err := list(t, h, who, kinds(enum(rq.ModerationCase), enum(rq.AuthorityOrder)))
	if err != nil || len(resp.Items) != 0 || resp.NextPageToken != "" || len(f.calls) != 0 {
		t.Errorf("全部沒有權限：err=%v items=%d token=%q 呼叫=%v", err, len(resp.GetItems()), resp.GetNextPageToken(), f.calls)
	}
	none := newAdmin(f)
	f.calls = nil
	resp, err = list(t, none, asNoRole, kinds())
	if err != nil || len(resp.Items) != 0 || len(f.calls) != 0 {
		t.Errorf("沒有角色：err=%v items=%d 呼叫=%v", err, len(resp.GetItems()), f.calls)
	}
	f.calls = nil
	if _, err := list(t, newAdmin(f), asOwner, kinds()); err != nil || len(f.calls[0].kinds) != 17 {
		t.Errorf("OWNER：%v %v", err, f.calls)
	}
	f.calls = nil
	for name, who := range map[string]string{"沒有呼叫者": asNobody, "帳號": asAccount} {
		_, err := list(t, newAdmin(f), who, kinds())
		if c := connect.CodeOf(err); c != connect.CodeUnauthenticated && c != connect.CodePermissionDenied {
			t.Errorf("%s：err=%v", name, err)
		}
	}
	if len(f.calls) != 0 {
		t.Errorf("沒有管理員卻呼叫了模組")
	}
}

func TestModuleErrorsAreMappedByTheirCategory(t *testing.T) {
	_, err := list(t, newAdmin(&fakeLister{err: apperr.DeveloperOnly(apperr.KindInvalidInput, "x")}), asOwner, &adminpb.ListReviewQueueRequest{})
	wantInvalid(t, "模組的 InvalidInput", err)
	if _, err := list(t, newAdmin(&fakeLister{err: errors.New("boom")}), asOwner, &adminpb.ListReviewQueueRequest{}); connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("沒有分類的錯誤：%v", err)
	}
}

func TestToProtoBuildsTheSubjectOfEachKind(t *testing.T) {
	pos, acc, store := int16(2), idfixture.Account(901), idfixture.Store(42)
	orderNo := "O-9"
	start, due := now.Add(-time.Hour), now.Add(time.Hour)
	for _, tt := range []struct {
		item rq.Item
		want func(*adminpb.ReviewQueueItem) string
		with string
	}{
		{rq.Item{Kind: rq.CaseInquiryOverdue, CaseID: new(ids.New[ids.CaseID](uuid.NewV7)), InquiryID: new(ids.New[ids.CaseInquiryID](uuid.NewV7))}, func(p *adminpb.ReviewQueueItem) string {
			return p.GetCaseInquiry().GetCaseId() + "/" + p.GetCaseInquiry().GetInquiryId()
		}, "case_inquiry"},
		{rq.Item{Kind: rq.AuthorityOrder, AuthorityOrderID: new(ids.New[ids.AuthorityOrderID](uuid.NewV7))}, func(p *adminpb.ReviewQueueItem) string { return p.GetAuthorityOrderId() }, "order"},
		{rq.Item{Kind: rq.AuthorityTargetNotice, AuthorityOrderID: new(ids.New[ids.AuthorityOrderID](uuid.NewV7)), TargetPosition: &pos, AccountID: &acc}, func(p *adminpb.ReviewQueueItem) string {
			r := p.GetAuthorityTarget()
			return r.GetOrderId() + "/" + string(rune('0'+r.GetPosition())) + "/" + r.GetAccountId()
		}, "target"},
		{rq.Item{Kind: rq.MeasureAppeal, MeasureID: new(ids.New[ids.MeasureID](uuid.NewV7)), RequestID: new(ids.New[ids.MeasureRequestID](uuid.NewV7))}, func(p *adminpb.ReviewQueueItem) string {
			return p.GetMeasureRequest().GetMeasureId() + "/" + p.GetMeasureRequest().GetRequestId()
		}, "measure_request"},
		{rq.Item{Kind: rq.MeasureLiftRequest, MeasureID: new(ids.New[ids.MeasureID](uuid.NewV7)), RequestID: new(ids.New[ids.MeasureRequestID](uuid.NewV7))}, func(p *adminpb.ReviewQueueItem) string {
			return p.GetMeasureRequest().GetMeasureId() + "/" + p.GetMeasureRequest().GetRequestId()
		}, "measure_request"},
		{rq.Item{Kind: rq.MeasureReview, MeasureID: new(ids.New[ids.MeasureID](uuid.NewV7))}, func(p *adminpb.ReviewQueueItem) string { return p.GetMeasureId() }, "measure"},
		{rq.Item{Kind: rq.KYCApplication, KYCApplicationID: new(uuid.NewV7()), StoreID: &store}, func(p *adminpb.ReviewQueueItem) string {
			return p.GetKycApplication().GetStoreId() + "/" + p.GetKycApplication().GetApplicationId()
		}, "kyc"},
		{rq.Item{Kind: rq.SharedBankAccount, MeasureID: new(ids.New[ids.MeasureID](uuid.NewV7)), AccountID: &acc}, func(p *adminpb.ReviewQueueItem) string {
			return p.GetSharedBankAccount().GetMeasureId() + "/" + p.GetSharedBankAccount().GetAccountId()
		}, "shared_bank_account"},
		{rq.Item{Kind: rq.ModerationCase, CaseID: new(ids.New[ids.CaseID](uuid.NewV7))}, func(p *adminpb.ReviewQueueItem) string { return p.GetModerationCaseId() }, "moderation_case"},
		{rq.Item{Kind: rq.ContentMatch, MatchReviewID: new(ids.New[ids.MatchReviewID](uuid.NewV7))}, func(p *adminpb.ReviewQueueItem) string { return p.GetMatchReviewId() }, "match_review"},
		{rq.Item{Kind: rq.PaymentAccountCreateFailed}, func(p *adminpb.ReviewQueueItem) string { return p.GetPaymentAccount().GetStoreId() }, "payment_account_create_failed"},
		{rq.Item{Kind: rq.PaymentAccountPurgeStuck}, func(p *adminpb.ReviewQueueItem) string { return p.GetPaymentAccount().GetStoreId() }, "payment_account_purge_stuck"},
		{rq.Item{Kind: rq.PaymentRefundNeedsAction, OrderNo: &orderNo}, func(p *adminpb.ReviewQueueItem) string {
			return p.GetPaymentRefund().GetRefundId() + "/" + p.GetPaymentRefund().GetOrderNo()
		}, "payment_refund"},
		{rq.Item{Kind: rq.PaymentRefundDuplicate, OrderNo: &orderNo}, func(p *adminpb.ReviewQueueItem) string {
			return p.GetPaymentRefundDuplicate().GetDuplicateId() + "/" + p.GetPaymentRefundDuplicate().GetOrderNo()
		}, "payment_refund_duplicate"},
		{rq.Item{Kind: rq.PaymentDisputeNeedsAssignment, OrderNo: &orderNo}, func(p *adminpb.ReviewQueueItem) string {
			return p.GetPaymentDispute().GetDisputeId() + "/" + p.GetPaymentDispute().GetOrderNo()
		}, "payment_dispute_assignment"},
		{rq.Item{Kind: rq.PaymentDisputeDebitUnreadable, OrderNo: &orderNo}, func(p *adminpb.ReviewQueueItem) string {
			return p.GetPaymentDispute().GetDisputeId() + "/" + p.GetPaymentDispute().GetOrderNo()
		}, "payment_dispute_unreadable"},
		{rq.Item{Kind: rq.PaymentEarningsMismatch, OrderNo: &orderNo}, func(p *adminpb.ReviewQueueItem) string {
			return p.GetPaymentEarningsMismatch().GetOrderNo()
		}, "payment_earnings_mismatch"},
	} {
		it := tt.item
		it.ItemID, it.Start, it.Due = "x", start, due
		if it.StoreID == nil {
			it.StoreID = &store
		}
		it.StoreName = "範例小農"
		p, err := toProto(it)
		if err != nil {
			t.Errorf("%s：%v", it.Kind, err)
			continue
		}
		var shown []string
		for _, u := range []*uuid.UUID{ids.UUIDPtr(it.CaseID), ids.UUIDPtr(it.InquiryID), ids.UUIDPtr(it.AuthorityOrderID), ids.UUIDPtr(it.MeasureID), ids.UUIDPtr(it.RequestID), it.KYCApplicationID, ids.UUIDPtr(it.MatchReviewID)} {
			if u != nil {
				shown = append(shown, u.String())
			}
		}
		got := tt.want(p)
		if got == "" || got == "/" {
			t.Errorf("%s：subject 是空的：%v", it.Kind, p)
		}
		for _, u := range shown {
			if !strings.Contains(got, u) {
				t.Errorf("%s：subject %q 少了 %s", it.Kind, got, u)
			}
		}
		if p.GetKind() == adminpb.ReviewQueueItemKind_REVIEW_QUEUE_ITEM_KIND_UNSPECIFIED || rpc.EnumFromProto[rq.Kind](p.GetKind()) != it.Kind {
			t.Errorf("%s：kind 轉成 %v", it.Kind, p.GetKind())
		}
		if p.GetStoreId() != idfixture.Store(42).String() || p.GetStoreName() != "範例小農" {
			t.Errorf("%s：店家 %q/%q", it.Kind, p.GetStoreId(), p.GetStoreName())
		}
		if !p.GetDeadline().GetStartTime().AsTime().Equal(start) || !p.GetDeadline().GetDueTime().AsTime().Equal(due) {
			t.Errorf("%s：期限 %v", it.Kind, p.GetDeadline())
		}
		set := 0
		for _, s := range []string{p.GetAuthorityOrderId(), p.GetMeasureId(), p.GetModerationCaseId()} {
			if s != "" {
				set++
			}
		}
		for _, present := range []bool{p.GetCaseInquiry() != nil, p.GetAuthorityTarget() != nil, p.GetMeasureRequest() != nil, p.GetKycApplication() != nil, p.GetPaymentAccount() != nil, p.GetSharedBankAccount() != nil, p.GetMatchReviewId() != "", p.GetPaymentRefund() != nil, p.GetPaymentRefundDuplicate() != nil, p.GetPaymentDispute() != nil, p.GetPaymentEarningsMismatch() != nil} {
			if present {
				set++
			}
		}
		if set != 1 {
			t.Errorf("%s：設了 %d 支 subject", it.Kind, set)
		}
		for name, drop := range map[string]func(*rq.Item){
			"case_id": func(i *rq.Item) { i.CaseID = nil }, "inquiry_id": func(i *rq.Item) { i.InquiryID = nil },
			"authority_order_id": func(i *rq.Item) { i.AuthorityOrderID = nil }, "position": func(i *rq.Item) { i.TargetPosition = nil },
			"account_id": func(i *rq.Item) { i.AccountID = nil }, "measure_id": func(i *rq.Item) { i.MeasureID = nil }, "request_id": func(i *rq.Item) { i.RequestID = nil },
			"kyc_application_id": func(i *rq.Item) { i.KYCApplicationID = nil }, "match_review_id": func(i *rq.Item) { i.MatchReviewID = nil },
		} {
			c := it
			drop(&c)
			needed := (name == "case_id" && it.CaseID != nil) || (name == "inquiry_id" && it.InquiryID != nil) ||
				(name == "authority_order_id" && it.AuthorityOrderID != nil) || (name == "position" && it.TargetPosition != nil) || (name == "account_id" && it.AccountID != nil) ||
				(name == "measure_id" && it.MeasureID != nil) || (name == "request_id" && it.RequestID != nil) ||
				(name == "kyc_application_id" && it.KYCApplicationID != nil) || (name == "match_review_id" && it.MatchReviewID != nil)
			if _, err := toProto(c); needed && err == nil {
				t.Errorf("%s：缺 %s 卻沒有回錯", it.Kind, name)
			}
		}
	}
	o := rq.Item{Kind: rq.AuthorityOrder, ItemID: "x", AuthorityOrderID: new(ids.New[ids.AuthorityOrderID](uuid.NewV7)), Start: start, Due: due}
	if p, err := toProto(o); err != nil || p.GetStoreId() != "" || p.GetStoreName() != "" {
		t.Errorf("沒有店家的來函：%v %v", p, err)
	}
	for _, k := range []rq.Kind{"", "BOGUS"} {
		if _, err := toProto(rq.Item{Kind: k, ItemID: "x", Start: start, Due: due}); err == nil {
			t.Errorf("種類 %q 被轉成了 proto", k)
		}
	}
}

func TestPageTokenSurvivesAPermissionChangeMidwayThroughThePages(t *testing.T) {
	f := &fakeLister{}
	for i := range 4 {
		f.items = append(f.items, caseItem(string(rune('a'+i)), now.Add(time.Duration(i)*time.Hour)))
	}
	allowed := map[adminperm.Permission]bool{adminperm.ModerationCasesList: true}
	h := newAdmin(f)
	h.allows = func(_ identity.Principal, p adminperm.Permission) bool { return allowed[p] }
	first, err := list(t, h, asOwner, &adminpb.ListReviewQueueRequest{PageSize: 2})
	if err != nil || first.NextPageToken == "" {
		t.Fatalf("第一頁：%v", err)
	}
	allowed[adminperm.SellerKYCApplicationsList] = true
	if _, err := list(t, h, asOwner, &adminpb.ListReviewQueueRequest{PageSize: 2, PageToken: first.NextPageToken}); err != nil {
		t.Errorf("權限改變之後 token 失效：%v", err)
	}
}

func TestModerationCaseKindRequiresTheCasesListPermission(t *testing.T) {
	enum := rpc.EnumToProto[adminpb.ReviewQueueItemKind](rq.ModerationCase)
	for _, tt := range []struct {
		name  string
		allow adminperm.Permission
		want  bool
	}{
		{"有 moderation.cases.list", adminperm.ModerationCasesList, true},
		{"只有 moderation.cases.get", adminperm.ModerationCasesGet, false},
		{"只有 seller 的認定讀取權", adminperm.ModerationViolationsList, false},
	} {
		f := &fakeLister{}
		h := newAdmin(f)
		h.allows = func(_ identity.Principal, p adminperm.Permission) bool { return p == tt.allow }
		if _, err := list(t, h, asOwner, &adminpb.ListReviewQueueRequest{}); err != nil {
			t.Fatal(err)
		}
		got := len(f.calls) == 1 && slices.Contains(f.calls[0].kinds, rq.ModerationCase)
		if got != tt.want {
			t.Errorf("%s：空的 kinds 是否含 MODERATION_CASE = %v，預期 %v", tt.name, got, tt.want)
		}
		f.calls = nil
		if _, err := list(t, h, asOwner, &adminpb.ListReviewQueueRequest{Kinds: []adminpb.ReviewQueueItemKind{enum}}); err != nil {
			t.Fatal(err)
		}
		if asked := len(f.calls) == 1; asked != tt.want {
			t.Errorf("%s：明確請求後是否呼叫模組 = %v，預期 %v", tt.name, asked, tt.want)
		}
	}
}
