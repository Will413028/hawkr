package identity

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/common/v1alpha1"
	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/identity/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
	"github.com/Will413028/hawkr/backend/internal/platform/reveal"
)

func TestAdminSessionCarriesThePlatformAcceptedCurrencies(t *testing.T) {
	res := adminSession(identity.Admin{ID: 7, Email: "ops@example.test"})
	if res.GetAdmin().GetId() != "7" || res.GetAdmin().GetEmail() != "ops@example.test" {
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
}

func (f *fakeAccounts) ListAccounts(context.Context, identity.ListAccountsInput) (identity.AccountPage, error) {
	return identity.AccountPage{Accounts: []identity.Account{f.account}, Total: 1}, nil
}

func (f *fakeAccounts) Account(context.Context, int64) (identity.Account, error) {
	return f.account, nil
}

func (f *fakeAccounts) AdminRevealEmail(_ context.Context, actor adminaudit.Actor, _ int64, grounds reveal.ContactGrounds) (string, error) {
	f.actors, f.revealed = append(f.actors, actor), append(f.revealed, grounds)
	if f.err != nil {
		return f.account.Email, f.err
	}
	return f.account.Email, grounds.Validate()
}

func adminContext() context.Context {
	return rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAdmin, ID: 9})
}

func TestAccountReadsMaskTheEmail(t *testing.T) {
	h := NewAdmin(&fakeAccounts{account: identity.Account{ID: 4, Email: "will@example.com"}}, nil, nil)
	list, err := h.ListAccounts(adminContext(), connect.NewRequest(&adminpb.ListAccountsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	one, err := h.GetAccount(adminContext(), connect.NewRequest(&adminpb.GetAccountRequest{AccountId: "4"}))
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

func revealEmailRequest(reason commonpb.ContactRevealReason) *connect.Request[adminpb.RevealAccountEmailRequest] {
	return connect.NewRequest(&adminpb.RevealAccountEmailRequest{AccountId: "4", Reason: reason})
}

func TestRevealAccountEmailNamesTheAdminAndWithholdsOnFailure(t *testing.T) {
	f := &fakeAccounts{account: identity.Account{ID: 4, Email: "will@example.com"}}
	h := NewAdmin(f, nil, nil)
	req := revealEmailRequest(commonpb.ContactRevealReason_CONTACT_REVEAL_REASON_USER_SUPPORT)
	if _, err := h.RevealAccountEmail(context.Background(), req); err == nil || len(f.revealed) != 0 {
		t.Fatalf("anonymous reveal = %v", err)
	}
	res, err := h.RevealAccountEmail(adminContext(), req)
	if err != nil || res.Msg.GetEmail() != "will@example.com" {
		t.Fatalf("reveal = %v, %v", res, err)
	}
	if f.revealed[0].Reason != reveal.ContactReasonUserSupport || f.actors[0].AdminID != 9 {
		t.Fatalf("grounds = %+v, actor = %+v", f.revealed[0], f.actors[0])
	}
	f.err = errors.New("audit unavailable")
	if res, err := h.RevealAccountEmail(adminContext(), req); err == nil || res != nil {
		t.Fatalf("failed audit returned %v, %v", res, err)
	}
}

func TestRevealAccountEmailNeedsAReason(t *testing.T) {
	h := NewAdmin(&fakeAccounts{}, nil, nil)
	res, err := h.RevealAccountEmail(adminContext(), revealEmailRequest(0))
	if res != nil || apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("reveal = %v, %v", res, err)
	}
}
