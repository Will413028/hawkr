package seller

import (
	"context"
	"errors"
	"strings"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/common/v1"
	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/reveal"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type contactModule struct {
	fakeAdminModule
	revealed []reveal.ContactGrounds
	actors   []adminaudit.Actor
	err      error
}

func (m *contactModule) AdminRevealContact(_ context.Context, actor adminaudit.Actor, _ uuid.UUID, grounds reveal.ContactGrounds) (model.Store, error) {
	m.actors, m.revealed = append(m.actors, actor), append(m.revealed, grounds)
	if m.err != nil {
		return storeWithContact(), m.err
	}
	return storeWithContact(), grounds.Validate()
}

func storeWithContact() model.Store {
	name, mobile, phone := "王小明", "0912345678", "02-87654321"
	s := currentStore()
	s.ContactName, s.ContactMobile, s.ContactPhone = &name, &mobile, &phone
	s.Address = &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000010", PostalCode: "100", Lines: []string{"測試路 1 號"}}
	return s
}

var rawContact = []string{"王小明", "0912345678", "02-87654321", "測試路", `"100"`}

func requireNoRawContact(t *testing.T, message proto.Message) {
	t.Helper()
	body, err := protojson.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range rawContact {
		if strings.Contains(string(body), raw) {
			t.Errorf("response carries %s: %s", raw, body)
		}
	}
}

func TestAdminStoreReadsMaskTheContact(t *testing.T) {
	store := storeWithContact()
	m := &contactModule{fakeAdminModule: fakeAdminModule{byIDs: []model.Store{store}, listPage: model.StorePage{Items: []model.StoreListItem{{Store: store}}}}}
	h := newTestAdmin(m)
	list, err := h.ListStores(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.ListStoresRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	batch, err := h.BatchGetStores(adminCtx(idfixture.Admin(1)), connect.NewRequest(&adminpb.BatchGetStoresRequest{Ids: []string{idfixture.Store(1).String()}}))
	if err != nil {
		t.Fatal(err)
	}
	requireNoRawContact(t, list.Msg)
	requireNoRawContact(t, batch.Msg)
	got := batch.Msg.GetStores()[0]
	if got.GetContactName() != "王***明" || got.GetContactMobile() != "***-678" || got.GetContactPhone() != "***-321" ||
		got.GetAddress().GetAdministrativeArea() != "63000" || got.GetAddress().GetLocality() != "63000010" {
		t.Fatalf("masked store = %v", got)
	}
}

func TestAdminStoreWithoutContactStaysEmpty(t *testing.T) {
	h := newTestAdmin(&fakeAdminModule{})
	out, err := h.toStore(model.Store{})
	if err != nil {
		t.Fatal(err)
	}
	if out.GetContactName() != "" || out.GetContactMobile() != "" || out.GetContactPhone() != "" || out.GetAddress() != nil {
		t.Fatalf("store = %v", out)
	}
}

func revealStoreRequest(reason commonpb.ContactRevealReason) *connect.Request[adminpb.RevealStoreContactRequest] {
	return connect.NewRequest(&adminpb.RevealStoreContactRequest{Id: idfixture.Store(1).String(), Reason: reason, CaseReference: "HK-2026-1"})
}

func TestRevealStoreContactNamesTheAdminAndWithholdsOnFailure(t *testing.T) {
	m := &contactModule{}
	h := newTestAdmin(m)
	req := revealStoreRequest(commonpb.ContactRevealReason_CONTACT_REVEAL_REASON_REVIEW_FOLLOW_UP)
	if _, err := h.RevealStoreContact(accountCtx(idfixture.Account(5)), req); err == nil || len(m.revealed) != 0 {
		t.Fatalf("customer reveal = %v", err)
	}
	res, err := h.RevealStoreContact(adminCtx(idfixture.Admin(9)), req)
	if err != nil {
		t.Fatal(err)
	}
	got := res.Msg
	if got.GetContactName() != "王小明" || got.GetContactMobile() != "0912345678" || got.GetContactPhone() != "02-87654321" ||
		got.GetAddress().GetPostalCode() != "100" || len(got.GetAddress().GetAddressLines()) != 1 {
		t.Fatalf("revealed = %v", got)
	}
	want := reveal.ContactGrounds{Reason: reveal.ContactReasonReviewFollowUp, CaseReference: "HK-2026-1"}
	if m.revealed[0] != want || m.actors[0].AdminID != idfixture.Admin(9) {
		t.Fatalf("grounds = %+v, actor = %+v", m.revealed[0], m.actors[0])
	}
	m.err = errors.New("audit unavailable")
	if res, err := h.RevealStoreContact(adminCtx(idfixture.Admin(9)), req); err == nil || res != nil {
		t.Fatalf("failed audit returned %v, %v", res, err)
	}
}

func TestRevealStoreContactNeedsAReason(t *testing.T) {
	h := newTestAdmin(&contactModule{})
	for _, reason := range []commonpb.ContactRevealReason{0, 99} {
		res, err := h.RevealStoreContact(adminCtx(idfixture.Admin(9)), revealStoreRequest(reason))
		if res != nil || apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("reason %d = %v, %v", reason, res, err)
		}
	}
}

func TestContactRevealReasonsMatchTheContract(t *testing.T) {
	if got := rpc.EnumMismatches[commonpb.ContactRevealReason](reveal.ContactReasons()); len(got) != 0 {
		t.Fatal(got)
	}
}

func accountCtx(id ids.AccountID) context.Context {
	return rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: id})
}
