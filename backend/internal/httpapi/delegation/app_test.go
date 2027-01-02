package delegation

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"

	dpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/delegation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/delegation/v1/delegationv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeActivity struct {
	sessionStores []ids.StoreID
	actionStores  []ids.StoreID
	sessions      moddelegation.SellerSessionPage
	actions       moddelegation.SellerActionPage
}

func (f *fakeActivity) StoreDelegationSessions(_ context.Context, storeID ids.StoreID, _ moddelegation.DelegationPaging[ids.DelegationSessionID]) (moddelegation.SellerSessionPage, error) {
	f.sessionStores = append(f.sessionStores, storeID)
	return f.sessions, nil
}

func (f *fakeActivity) StoreDelegationActions(_ context.Context, storeID ids.StoreID, _ ids.DelegationSessionID, _ moddelegation.DelegationPaging[ids.AdminAuditLogID]) (moddelegation.SellerActionPage, error) {
	f.actionStores = append(f.actionStores, storeID)
	return f.actions, nil
}

type fakeStores map[ids.AccountID]ids.StoreID

func (s fakeStores) ActingStore(_ context.Context, accountID ids.AccountID, _ seller.Capability) (seller.Store, error) {
	return seller.Store{StoreID: s[accountID]}, nil
}

func (s fakeStores) CurrentStore(context.Context, ids.AccountID) (seller.Store, error) {
	return seller.Store{}, errors.New("紀錄要以能力取店家")
}

var testAccess = map[string]rpc.Access{
	delegationv1connect.DelegationAppServiceListMyDelegationSessionsProcedure: {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapAccountSelfRead)},
	delegationv1connect.DelegationAppServiceListMyDelegationActionsProcedure:  {Identities: rpc.CallerStore, Seller: rpc.AtResolver(seller.CapAccountSelfRead)},
}

func declaredActivity(ctx context.Context, method string) context.Context {
	procedure := "/hawkr.delegation.v1.DelegationAppService/" + method
	return rpc.WithAccess(ctx, procedure, testAccess[procedure])
}

func TestActivityIsScopedToTheCallersOwnStore(t *testing.T) {
	m := &fakeActivity{}
	h := NewApp(m, rpc.NewCaller(nil, fakeStores{idfixture.Account(5): idfixture.Store(77), idfixture.Account(6): idfixture.Store(88)}))
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(5)})
	if _, err := h.ListMyDelegationSessions(declaredActivity(ctx, "ListMyDelegationSessions"), connect.NewRequest(&dpb.ListMyDelegationSessionsRequest{})); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ListMyDelegationActions(declaredActivity(ctx, "ListMyDelegationActions"), connect.NewRequest(&dpb.ListMyDelegationActionsRequest{SessionId: "0196a2b0-0000-7000-8000-000000000009"})); err != nil {
		t.Fatal(err)
	}
	if len(m.sessionStores) != 1 || m.sessionStores[0] != idfixture.Store(77) || len(m.actionStores) != 1 || m.actionStores[0] != idfixture.Store(77) {
		t.Fatalf("模組只收到呼叫者的店家：%v %v", m.sessionStores, m.actionStores)
	}
}

func TestActivityTokenOfAnotherStoreIsRefused(t *testing.T) {
	m := &fakeActivity{sessions: moddelegation.SellerSessionPage{
		Sessions: []moddelegation.SellerSession{{ID: ids.MustParse[ids.DelegationSessionID]("0196a2b0-0000-7000-8000-000000000009")}},
		Next:     &moddelegation.PageKey[ids.DelegationSessionID]{CreatedAt: time.Unix(1_800_000_000, 0).UTC(), ID: ids.MustParse[ids.DelegationSessionID]("0196a2b0-0000-7000-8000-000000000009")},
	}}
	h := NewApp(m, rpc.NewCaller(nil, fakeStores{idfixture.Account(5): idfixture.Store(77), idfixture.Account(6): idfixture.Store(88)}))
	mine := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(5)})
	theirs := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(6)})
	first, err := h.ListMyDelegationSessions(declaredActivity(mine, "ListMyDelegationSessions"), connect.NewRequest(&dpb.ListMyDelegationSessionsRequest{}))
	if err != nil || first.Msg.GetNextPageToken() == "" {
		t.Fatalf("= %+v, %v", first, err)
	}
	if _, err := h.ListMyDelegationSessions(declaredActivity(theirs, "ListMyDelegationSessions"), connect.NewRequest(&dpb.ListMyDelegationSessionsRequest{PageToken: first.Msg.GetNextPageToken()})); err == nil {
		t.Fatal("別家店的 page token 要被拒絕")
	}
}

func TestActivityRefusesATokenWhoseIDIsNotAUUID(t *testing.T) {
	m := &fakeActivity{}
	h := NewApp(m, rpc.NewCaller(nil, fakeStores{idfixture.Account(5): idfixture.Store(77)}))
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(5)})
	scope := rpc.PageScope(delegationv1connect.DelegationAppServiceListMyDelegationSessionsProcedure, idfixture.Store(77))
	token := rpc.TokenFor(scope, pageCursor{T: time.Unix(1_800_000_000, 0).UTC(), ID: "not-a-uuid"})
	_, err := h.ListMyDelegationSessions(declaredActivity(ctx, "ListMyDelegationSessions"), connect.NewRequest(&dpb.ListMyDelegationSessionsRequest{PageToken: token}))
	if apperr.KindOf(err) != apperr.KindInvalidInput || !strings.Contains(err.Error(), "page_token is not valid") {
		t.Fatalf("分頁 token 的 ID 不是 UUID 要回無效分頁 token：%v", err)
	}
	if len(m.sessionStores) != 0 {
		t.Fatalf("被拒絕的請求不得進到模組：%v", m.sessionStores)
	}
}

func TestActivityRefusesAdminsAndAnonymousCallers(t *testing.T) {
	m := &fakeActivity{}
	h := NewApp(m, rpc.NewCaller(nil, fakeStores{idfixture.Account(5): idfixture.Store(77)}))
	admin := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(5)})
	if _, err := h.ListMyDelegationSessions(declaredActivity(admin, "ListMyDelegationSessions"), connect.NewRequest(&dpb.ListMyDelegationSessionsRequest{})); connect.CodeOf(rpc.ConnectError(admin, err)) != connect.CodePermissionDenied {
		t.Fatalf("管理員（含代行的操作者）不能讀：%v", err)
	}
	if _, err := h.ListMyDelegationActions(declaredActivity(admin, "ListMyDelegationActions"), connect.NewRequest(&dpb.ListMyDelegationActionsRequest{SessionId: "1"})); connect.CodeOf(rpc.ConnectError(admin, err)) != connect.CodePermissionDenied {
		t.Fatalf("管理員不能讀動作：%v", err)
	}
	if _, err := h.ListMyDelegationSessions(declaredActivity(context.Background(), "ListMyDelegationSessions"), connect.NewRequest(&dpb.ListMyDelegationSessionsRequest{})); err == nil {
		t.Fatal("沒有呼叫者要被拒絕")
	}
	if len(m.sessionStores)+len(m.actionStores) != 0 {
		t.Fatal("被拒絕時不碰模組")
	}
}

func TestSellerStateIsTheCoarseEndCategory(t *testing.T) {
	cases := []struct {
		s    moddelegation.SellerSession
		want dpb.SellerDelegationState
	}{
		{moddelegation.SellerSession{Active: true}, dpb.SellerDelegationState_SELLER_DELEGATION_STATE_ACTIVE},
		{moddelegation.SellerSession{EndReason: moddelegation.EndedByOperator}, dpb.SellerDelegationState_SELLER_DELEGATION_STATE_ENDED},
		{moddelegation.SellerSession{EndReason: moddelegation.OperatorSignedOut}, dpb.SellerDelegationState_SELLER_DELEGATION_STATE_ENDED},
		{moddelegation.SellerSession{EndReason: moddelegation.StoreUnavailable}, dpb.SellerDelegationState_SELLER_DELEGATION_STATE_ENDED},
		{moddelegation.SellerSession{EndReason: moddelegation.EndExpired}, dpb.SellerDelegationState_SELLER_DELEGATION_STATE_EXPIRED},
		{moddelegation.SellerSession{EndReason: moddelegation.EndIdleExpired}, dpb.SellerDelegationState_SELLER_DELEGATION_STATE_EXPIRED},
		{moddelegation.SellerSession{}, dpb.SellerDelegationState_SELLER_DELEGATION_STATE_EXPIRED},
		{moddelegation.SellerSession{EndReason: moddelegation.EndRevoked, Revoked: true}, dpb.SellerDelegationState_SELLER_DELEGATION_STATE_REVOKED},
		{moddelegation.SellerSession{EndReason: moddelegation.EndedByOperator, Revoked: true}, dpb.SellerDelegationState_SELLER_DELEGATION_STATE_REVOKED},
	}
	for _, c := range cases {
		if got := sellerStateToProto(c.s); got != c.want {
			t.Errorf("%+v = %v，要 %v", c.s, got, c.want)
		}
	}
}

func TestSessionAndActionMappingKeepsWhatTheSellerSees(t *testing.T) {
	end := time.Unix(1_800_000_600, 0).UTC()
	s := sellerSessionPB(moddelegation.SellerSession{
		ID: ids.MustParse[ids.DelegationSessionID]("0196a2b0-0000-7000-8000-000000000009"), DisplayCode: "OPS-0123456789ABC", AdminName: "王小明", Reason: moddelegation.ReasonContentGovernance, CaseReference: "HK-2026-0001",
		Capabilities: []moddelegation.Capability{moddelegation.CapabilityProductsRead}, IssuedAt: time.Unix(1_800_000_000, 0).UTC(), EndedAt: &end,
		EndReason: moddelegation.EndedByOperator, ReadCount: 1, ChangeCount: 2, RevealCount: 3,
	})
	if s.GetId() != "0196a2b0-0000-7000-8000-000000000009" || s.GetAdminDisplayName() != "王小明" || s.GetReason() != dpb.DelegationReason_DELEGATION_REASON_CONTENT_GOVERNANCE ||
		s.GetCaseReference() != "HK-2026-0001" || len(s.GetCapabilities()) != 1 || !s.GetEndTime().AsTime().Equal(end) ||
		s.GetReadCount() != 1 || s.GetChangeCount() != 2 || s.GetRevealCount() != 3 || s.GetState() != dpb.SellerDelegationState_SELLER_DELEGATION_STATE_ENDED {
		t.Fatalf("session = %+v", s)
	}
	id := ids.New[ids.AdminAuditLogID](uuid.NewV7)
	a := sellerActionPB(moddelegation.SellerAction{
		ID: id, Action: moddelegation.AuditOrderPIIReveal, Capability: moddelegation.CapabilityOrdersRead, ResourceType: moddelegation.ResourceOrder,
		ResourceID: "O1", ResourceName: "", Result: moddelegation.AuditSucceeded, OccurredAt: end,
	})
	if a.GetId() != id.String() || a.GetAction() != dpb.AuditAction_AUDIT_ACTION_ORDER_PII_REVEAL || a.GetResourceType() != dpb.AuditResourceType_AUDIT_RESOURCE_TYPE_ORDER ||
		a.GetResult() != dpb.AuditResult_AUDIT_RESULT_SUCCEEDED || a.GetCapability() != dpb.Capability_CAPABILITY_ORDERS_READ {
		t.Fatalf("action = %+v", a)
	}
}

func TestSellerSessionsCarryTheRetentionFlagAndDays(t *testing.T) {
	m := &fakeActivity{sessions: moddelegation.SellerSessionPage{
		Sessions:           []moddelegation.SellerSession{{ID: ids.MustParse[ids.DelegationSessionID]("0196a2b0-0000-7000-8000-000000000001"), RecordsExpired: true}, {ID: ids.MustParse[ids.DelegationSessionID]("0196a2b0-0000-7000-8000-000000000002")}},
		AuditRetentionDays: 730,
	}}
	h := NewApp(m, rpc.NewCaller(nil, fakeStores{idfixture.Account(5): idfixture.Store(77)}))
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(5)})
	res, err := h.ListMyDelegationSessions(declaredActivity(ctx, "ListMyDelegationSessions"), connect.NewRequest(&dpb.ListMyDelegationSessionsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	got := res.Msg.GetSessions()
	if len(got) != 2 || !got[0].GetRecordsExpired() || got[1].GetRecordsExpired() || res.Msg.GetAuditRetentionDays() != 730 {
		t.Fatalf("= %v", res.Msg)
	}
}
