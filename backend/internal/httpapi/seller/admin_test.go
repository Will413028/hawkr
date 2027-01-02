package seller

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1/sellerv1connect"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeAdminModule struct {
	AdminModule
	byIDs    []model.Store
	idsAsked [][]ids.StoreID
	stores   model.Store
	list     model.StoreListInput
	listPage model.StorePage
}

func (f *fakeAdminModule) Store(context.Context, ids.StoreID) (model.Store, error) {
	return f.stores, nil
}

func (f *fakeAdminModule) AdminStores(_ context.Context, in model.StoreListInput) (model.StorePage, error) {
	f.list = in
	return f.listPage, nil
}

func (f *fakeAdminModule) StoresByIDs(_ context.Context, ids []ids.StoreID) ([]model.Store, error) {
	f.idsAsked = append(f.idsAsked, ids)
	return f.byIDs, nil
}

func adminCtx(id uuid.UUID) context.Context {
	return rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: id})
}

func newTestAdmin(m AdminModule) *Admin {
	sanctions, _ := m.(AdminSanctions)
	return NewAdmin(m, sanctions, &fakeModule{}, rpc.Images{}, nil, fakeLinks{}, slog.New(slog.DiscardHandler))
}

func wantInvalidArgument(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("要被拒絕")
	}
	for _, prefix := range []string{"invalid_argument", "invalid_input", "version_conflict"} {
		if strings.HasPrefix(err.Error(), prefix) {
			return
		}
	}
	t.Fatalf("err=%v，要被當成 client 的錯拒絕", err)
}

func TestAdminMethodsRejectMalformedIDs(t *testing.T) {
	h := newTestAdmin(&fakeAdminModule{})
	ctx := adminCtx(idfixture.Admin(1))
	for name, call := range map[string]func() error{
		"get": func() error {
			_, err := h.GetStore(ctx, connect.NewRequest(&adminpb.GetStoreRequest{Id: "x"}))
			return err
		},
	} {
		t.Run(name, func(t *testing.T) { wantInvalidArgument(t, call()) })
	}
}

func TestListStoresPageTokenIsBoundToItsFilters(t *testing.T) {
	cursor := &model.StoreCursor{CreatedAt: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), StoreID: idfixture.Store(5)}
	m := &fakeAdminModule{listPage: model.StorePage{Items: []model.StoreListItem{{Store: currentStore()}}, Next: cursor}}
	h := newTestAdmin(m)
	first, err := h.ListStores(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListStoresRequest{Query: "小農", PageSize: 1}))
	if err != nil {
		t.Fatal(err)
	}
	token := first.Msg.GetNextPageToken()
	if token == "" || m.list.Query != "小農" || m.list.PageSize != 1 || m.list.After != nil {
		t.Fatalf("token=%q list=%+v", token, m.list)
	}
	if _, err := h.ListStores(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListStoresRequest{Query: "小農", PageToken: token})); err != nil {
		t.Fatal(err)
	}
	if m.list.After == nil || *m.list.After != *cursor {
		t.Fatalf("after=%+v", m.list.After)
	}
	for name, req := range map[string]*adminpb.ListStoresRequest{
		"other query":   {Query: "別的", PageToken: token},
		"other status":  {Query: "小農", Status: pb.StoreStatus_STORE_STATUS_CLOSED, PageToken: token},
		"other kyc":     {Query: "小農", KycStatus: pb.KYCStatus_KYC_STATUS_APPROVED, PageToken: token},
		"other account": {Query: "小農", AccountId: idfixture.Account(7).String(), PageToken: token},
		"suspended":     {Query: "小農", Suspended: ptr(false), PageToken: token},
	} {
		_, err := h.ListStores(adminCtx(idfixture.Admin(1)), connect.NewRequest(req))
		if err == nil {
			t.Fatalf("%s: token 不該跨篩選使用", name)
		}
		wantInvalidArgument(t, err)
	}
	scope := sellerv1connect.SellerAdminServiceListStoresProcedure + "\x00x\x00\x00" + pb.KYCStatus_KYC_STATUS_UNSPECIFIED.String()
	_, err = h.ListStores(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListStoresRequest{Query: "x", PageToken: rpc.TokenFor(scope, &model.StoreCursor{})}))
	wantInvalidArgument(t, err)
}

func TestListStoresMapsFiltersAndLeavesUnspecifiedUnfiltered(t *testing.T) {
	m := &fakeAdminModule{}
	h := newTestAdmin(m)
	if _, err := h.ListStores(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListStoresRequest{})); err != nil {
		t.Fatal(err)
	}
	if len(m.list.Statuses) != 0 || m.list.KYCStatus != nil {
		t.Fatalf("UNSPECIFIED 不是篩選值：%+v", m.list)
	}
	if _, err := h.ListStores(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListStoresRequest{
		Status: pb.StoreStatus_STORE_STATUS_CLOSED, KycStatus: pb.KYCStatus_KYC_STATUS_SUBMITTED,
	})); err != nil {
		t.Fatal(err)
	}
	if len(m.list.Statuses) != 1 || m.list.Statuses[0] != model.Closed || m.list.KYCStatus == nil || *m.list.KYCStatus != model.KYCStatusSubmitted {
		t.Fatalf("list=%+v", m.list)
	}
	if m.list.AccountID != nil || m.list.Suspended != nil {
		t.Fatalf("沒有設定的篩選不能出現在模組的輸入：%+v", m.list)
	}
	if _, err := h.ListStores(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListStoresRequest{
		AccountId: idfixture.Account(7).String(), Suspended: ptr(false),
	})); err != nil {
		t.Fatal(err)
	}
	if m.list.AccountID == nil || *m.list.AccountID != idfixture.Account(7) ||
		m.list.Suspended == nil || *m.list.Suspended {
		t.Fatalf("list=%+v", m.list)
	}
	for _, bad := range []string{"abc", "0", "-3"} {
		_, err := h.ListStores(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListStoresRequest{AccountId: bad}))
		wantInvalidArgument(t, err)
	}
}

func TestAdminEnumsMatchTheModule(t *testing.T) {
	if got := rpc.EnumMismatches[adminpb.StoreCloser](model.ClosedByValues()); len(got) != 0 {
		t.Fatalf("StoreCloser：%v", got)
	}
}

func TestBatchGetStoresRejectsBadIDLists(t *testing.T) {
	h := newTestAdmin(&fakeAdminModule{})
	many := make([]string, maxBatchStores+1)
	for i := range many {
		many[i] = "1"
	}
	for name, ids := range map[string][]string{"empty": nil, "malformed": {"1", "x"}, "too many": many} {
		t.Run(name, func(t *testing.T) {
			_, err := h.BatchGetStores(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.BatchGetStoresRequest{Ids: ids}))
			wantInvalidArgument(t, err)
		})
	}
}

func TestBatchGetStoresReturnsTheModuleOrder(t *testing.T) {
	first, second := currentStore(), currentStore()
	first.StoreID, second.StoreID = idfixture.Store(21), idfixture.Store(22)
	m := &fakeAdminModule{byIDs: []model.Store{second, first}}
	res, err := newTestAdmin(m).BatchGetStores(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.BatchGetStoresRequest{Ids: []string{idfixture.Store(22).String(), idfixture.Store(21).String()}}))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.idsAsked) != 1 || len(m.idsAsked[0]) != 2 || m.idsAsked[0][0] != idfixture.Store(22) || m.idsAsked[0][1] != idfixture.Store(21) {
		t.Fatalf("ids = %v", m.idsAsked)
	}
	got := res.Msg.GetStores()
	if len(got) != 2 || got[0].GetId() != idfixture.Store(22).String() || got[1].GetId() != idfixture.Store(21).String() {
		t.Fatalf("stores = %v", got)
	}
}
