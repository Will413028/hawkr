package identity

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/common/v1"
	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/identity/v1"
	moderationpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
	"github.com/Will413028/hawkr/backend/internal/platform/reveal"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestAdminSessionCarriesThePlatformAcceptedCurrencies(t *testing.T) {
	res := adminSession(identity.Admin{ID: idfixture.Admin(7), Email: "ops@example.test"})
	if res.GetAdmin().GetId() != idfixture.Admin(7).String() || res.GetAdmin().GetEmail() != "ops@example.test" {
		t.Fatalf("admin = %v", res.GetAdmin())
	}
	got, want := res.GetAvailableCurrencyCodes(), money.Codes()
	if len(got) == 0 || !slices.Equal(got, want) {
		t.Fatalf("available_currency_codes = %v，預期平台幣別表 %v", got, want)
	}
}

type fakeAccounts struct {
	AdminAccounts
	account  identity.Account
	revealed []reveal.ContactGrounds
	actors   []adminaudit.Actor
	err      error
	listed   []identity.ListAccountsInput
}

func (f *fakeAccounts) ListAccounts(_ context.Context, in identity.ListAccountsInput) (identity.AccountPage, error) {
	f.listed = append(f.listed, in)
	return identity.AccountPage{Accounts: []identity.Account{f.account}, Total: 1}, nil
}

func (f *fakeAccounts) Account(context.Context, ids.AccountID) (identity.Account, error) {
	return f.account, nil
}

func (f *fakeAccounts) AdminRevealEmail(_ context.Context, actor adminaudit.Actor, _ ids.AccountID, grounds reveal.ContactGrounds) (string, error) {
	f.actors, f.revealed = append(f.actors, actor), append(f.revealed, grounds)
	if f.err != nil {
		return f.account.Email, f.err
	}
	return f.account.Email, grounds.Validate()
}

type fakeAdmins struct {
	AdminAccounts
	inputs []identity.ListAdminsInput
	page   identity.AdminPage
}

func (f *fakeAdmins) ListAdmins(_ context.Context, in identity.ListAdminsInput) (identity.AdminPage, error) {
	f.inputs = append(f.inputs, in)
	return f.page, nil
}

func TestListAdminsPagesWithAnOpaqueToken(t *testing.T) {
	created := time.Date(2026, 12, 1, 8, 30, 0, 123000, time.UTC)
	fake := &fakeAdmins{page: identity.AdminPage{
		Admins: []identity.Admin{{ID: idfixture.Admin(12), Email: "ops@example.test"}},
		Next:   &identity.AdminCursor{CreatedAt: created, ID: idfixture.Admin(12)},
	}}
	h := NewAdmin(fake, nil, nil, fakeAccountBuyers{}, fakeBuyerKinds{})
	first, err := h.ListAdmins(adminContext(), connect.NewRequest(&adminpb.ListAdminsRequest{PageSize: 1}))
	if err != nil {
		t.Fatal(err)
	}
	a := first.Msg.GetAdmins()
	if len(a) != 1 || a[0].GetId() != idfixture.Admin(12).String() || a[0].GetEmail() != "ops@example.test" || first.Msg.GetNextPageToken() == "" {
		t.Fatalf("first page = %v", first.Msg)
	}
	fake.page.Next = nil
	last, err := h.ListAdmins(adminContext(), connect.NewRequest(&adminpb.ListAdminsRequest{PageSize: 1, PageToken: first.Msg.GetNextPageToken()}))
	if err != nil || last.Msg.GetNextPageToken() != "" {
		t.Fatalf("last page = %v, %v", last, err)
	}
	if got := fake.inputs[1].After; got == nil || !got.CreatedAt.Equal(created) || got.ID != idfixture.Admin(12) || fake.inputs[1].Size != 1 {
		t.Fatalf("second input = %+v", fake.inputs[1])
	}
	_, err = h.ListAdmins(adminContext(), connect.NewRequest(&adminpb.ListAdminsRequest{PageToken: "not-a-token"}))
	if err == nil || rpc.ConnectError(adminContext(), err).Code() != connect.CodeInvalidArgument || len(fake.inputs) != 2 {
		t.Fatalf("bad token = %v, calls %d", err, len(fake.inputs))
	}
}

type fakeAccountBuyers struct {
	id         ids.BuyerID
	restricted bool
	err        error
}

func (f fakeAccountBuyers) CurrentBuyerIDsByAccounts(_ context.Context, accountIDs []ids.AccountID) (map[ids.AccountID]ids.BuyerID, error) {
	out := map[ids.AccountID]ids.BuyerID{}
	if !f.id.IsZero() {
		out[accountIDs[0]] = f.id
	}
	return out, f.err
}

func (fakeAccountBuyers) References(context.Context, []ids.AccountID, []ids.BuyerID) ([]buyer.Reference, error) {
	return nil, errors.New("not used")
}

func (f fakeAccountBuyers) AccountIDByBuyerID(_ context.Context, buyerID ids.BuyerID) (ids.AccountID, error) {
	if buyerID != f.id {
		return ids.AccountID{}, apperr.DeveloperOnly(apperr.KindNotFound, "none")
	}
	return idfixture.Account(4), nil
}

func (f fakeAccountBuyers) AccountRestricted(context.Context, ids.AccountID) (bool, error) {
	return f.restricted, nil
}

type fakeBuyerKinds struct {
	kinds []moderation.MeasureKind
	err   error
}

func (f fakeBuyerKinds) CreatableBuyerMeasureKinds(context.Context, ids.BuyerID) ([]moderation.MeasureKind, error) {
	return f.kinds, f.err
}

func adminContext() context.Context {
	return rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(9)})
}

func TestAccountReadsMaskTheEmail(t *testing.T) {
	h := NewAdmin(&fakeAccounts{account: identity.Account{ID: idfixture.Account(4), Email: "will@example.com"}}, nil, nil, fakeAccountBuyers{id: idfixture.Buyer(7)}, fakeBuyerKinds{})
	list, err := h.ListAccounts(adminContext(), connect.NewRequest(&adminpb.ListAccountsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	one, err := h.GetAccount(adminContext(), connect.NewRequest(&adminpb.GetAccountRequest{AccountId: idfixture.Account(4).String()}))
	if err != nil {
		t.Fatal(err)
	}
	for _, email := range []string{list.Msg.GetAccounts()[0].GetEmail(), one.Msg.GetAccount().GetEmail()} {
		if email != "w***@example.com" {
			t.Errorf("email = %q", email)
		}
	}
	body, err := protojson.Marshal(list.Msg)
	if err != nil || strings.Contains(string(body), "will@") {
		t.Fatalf("list = %s, %v", body, err)
	}
}

func TestListAccountsFillsTheCurrentBuyerAndFiltersByBuyerID(t *testing.T) {
	f := &fakeAccounts{account: identity.Account{ID: idfixture.Account(4)}}
	h := NewAdmin(f, nil, nil, fakeAccountBuyers{id: idfixture.Buyer(7)}, fakeBuyerKinds{})
	list := func(req *adminpb.ListAccountsRequest) (*adminpb.ListAccountsResponse, error) {
		res, err := h.ListAccounts(adminContext(), connect.NewRequest(req))
		if err != nil {
			return nil, err
		}
		return res.Msg, nil
	}
	got, err := list(&adminpb.ListAccountsRequest{BuyerId: idfixture.Buyer(7).String()})
	if err != nil || len(got.GetAccounts()) != 1 || got.GetAccounts()[0].GetBuyerId() != idfixture.Buyer(7).String() {
		t.Fatalf("list = %v, %v", got, err)
	}
	if len(f.listed) != 1 || f.listed[0].Filter.Owner != idfixture.Account(4) {
		t.Fatalf("filter = %+v", f.listed)
	}
	got, err = list(&adminpb.ListAccountsRequest{BuyerId: idfixture.Buyer(8).String()})
	if err != nil || len(got.GetAccounts()) != 0 || got.GetTotalSize() != 0 || len(f.listed) != 1 {
		t.Fatalf("unknown buyer = %v, %v, %d", got, err, len(f.listed))
	}
	_, err = list(&adminpb.ListAccountsRequest{BuyerId: idfixture.Buyer(7).String(), Email: "a@example.com"})
	if rpc.ConnectError(context.Background(), err).Code() != connect.CodeInvalidArgument || len(f.listed) != 1 {
		t.Fatalf("buyer_id with email = %v", err)
	}
}

func revealEmailRequest(reason commonpb.ContactRevealReason) *connect.Request[adminpb.RevealAccountEmailRequest] {
	return connect.NewRequest(&adminpb.RevealAccountEmailRequest{AccountId: idfixture.Account(4).String(), Reason: reason})
}

func TestRevealAccountEmailNamesTheAdminAndWithholdsOnFailure(t *testing.T) {
	f := &fakeAccounts{account: identity.Account{ID: idfixture.Account(4), Email: "will@example.com"}}
	h := NewAdmin(f, nil, nil, nil, nil)
	req := revealEmailRequest(commonpb.ContactRevealReason_CONTACT_REVEAL_REASON_USER_SUPPORT)
	if _, err := h.RevealAccountEmail(context.Background(), req); err == nil || len(f.revealed) != 0 {
		t.Fatalf("anonymous reveal = %v", err)
	}
	res, err := h.RevealAccountEmail(adminContext(), req)
	if err != nil || res.Msg.GetEmail() != "will@example.com" {
		t.Fatalf("reveal = %v, %v", res, err)
	}
	if f.revealed[0].Reason != reveal.ContactReasonUserSupport || f.actors[0].AdminID != idfixture.Admin(9) {
		t.Fatalf("grounds = %+v, actor = %+v", f.revealed[0], f.actors[0])
	}
	f.err = errors.New("audit unavailable")
	if res, err := h.RevealAccountEmail(adminContext(), req); err == nil || res != nil {
		t.Fatalf("failed audit returned %v, %v", res, err)
	}
}

func TestRevealAccountEmailNeedsAReason(t *testing.T) {
	h := NewAdmin(&fakeAccounts{}, nil, nil, nil, nil)
	res, err := h.RevealAccountEmail(adminContext(), revealEmailRequest(0))
	if res != nil || apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("reveal = %v, %v", res, err)
	}
}

func TestGetAccountReportsTheBuyerTheRestrictionAndTheCreatableKinds(t *testing.T) {
	account := &fakeAccounts{account: identity.Account{ID: idfixture.Account(4)}}
	warning := fakeBuyerKinds{kinds: []moderation.MeasureKind{moderation.MeasureWarning, moderation.MeasureBuyerRestriction}}
	for name, tc := range map[string]struct {
		buyers     fakeAccountBuyers
		buyerID    string
		restricted bool
		kinds      []moderationpb.MeasureKind
	}{
		"受限中":    {fakeAccountBuyers{id: idfixture.Buyer(7), restricted: true}, idfixture.Buyer(7).String(), true, []moderationpb.MeasureKind{moderationpb.MeasureKind_MEASURE_KIND_WARNING, moderationpb.MeasureKind_MEASURE_KIND_BUYER_RESTRICTION}},
		"沒有買家身分": {fakeAccountBuyers{}, "", false, nil},
	} {
		h := NewAdmin(account, nil, nil, tc.buyers, warning)
		got, err := h.GetAccount(adminContext(), connect.NewRequest(&adminpb.GetAccountRequest{AccountId: idfixture.Account(4).String()}))
		if err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		if got.Msg.GetAccount().GetBuyerId() != tc.buyerID || got.Msg.GetBuyerRestricted() != tc.restricted || !slices.Equal(got.Msg.GetCreatableMeasureKinds(), tc.kinds) {
			t.Errorf("%s = %v", name, got.Msg)
		}
	}
	h := NewAdmin(account, nil, nil, fakeAccountBuyers{id: idfixture.Buyer(7)}, fakeBuyerKinds{err: apperr.DeveloperOnly(apperr.KindInternal, "boom")})
	if _, err := h.GetAccount(adminContext(), connect.NewRequest(&adminpb.GetAccountRequest{AccountId: idfixture.Account(4).String()})); err == nil {
		t.Fatal("查可用種類失敗不能當成沒有可用種類")
	}
}
