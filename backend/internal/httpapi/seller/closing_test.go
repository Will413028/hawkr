package seller

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"uuid"

	"connectrpc.com/connect"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/measurepb"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type closingModule struct {
	fakeModule
	cancelled []ids.AccountID
}

func (m *closingModule) CancelClosing(_ context.Context, accountID ids.AccountID) (model.Store, error) {
	m.cancelled = append(m.cancelled, accountID)
	return currentStore(), nil
}

func closingApp(t *testing.T, payments *paymentModule, orders *closingOrders) *App {
	t.Helper()
	h, err := NewApp(&closingModule{}, rpc.Caller{}, &closingModule{}, &fakeModule{}, noProfileProducts{}, payments, orders, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}), fakeLinks{}, mustWebOrigin(t), unusedSources(), &delegationRunner{}, newMemIdem(), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestGetMyStoreTellsWhyTheStoreIsClosingAndWhatIsStillOpen(t *testing.T) {
	first, second := ids.New[ids.MeasureID](uuid.New), ids.New[ids.MeasureID](uuid.New)
	owner, termination := model.ClosingReason{Kind: model.ClosedByOwner}, pb.StoreClosingKind_STORE_CLOSING_KIND_TERMINATION
	for name, tc := range map[string]struct {
		status  model.Status
		reasons []model.ClosingReason
		kinds   []pb.StoreClosingKind
		cancel  bool
	}{
		"只有賣家自己": {model.Closing, []model.ClosingReason{owner}, []pb.StoreClosingKind{pb.StoreClosingKind_STORE_CLOSING_KIND_ACCOUNT_OWNER}, true},
		"刪除帳號":   {model.Closing, []model.ClosingReason{{Kind: model.ClosedByDeletion}}, []pb.StoreClosingKind{pb.StoreClosingKind_STORE_CLOSING_KIND_ACCOUNT_DELETION}, false},
		"兩個終止":   {model.Closing, []model.ClosingReason{{Kind: model.ClosedByTermination, SourceID: first}, {Kind: model.ClosedByTermination, SourceID: second}}, []pb.StoreClosingKind{termination}, false},
		"自己加終止":  {model.Closing, []model.ClosingReason{owner, {Kind: model.ClosedByTermination, SourceID: first}}, []pb.StoreClosingKind{pb.StoreClosingKind_STORE_CLOSING_KIND_ACCOUNT_OWNER, termination}, false},
		"已關閉":    {model.Closed, []model.ClosingReason{owner}, []pb.StoreClosingKind{pb.StoreClosingKind_STORE_CLOSING_KIND_ACCOUNT_OWNER}, false},
	} {
		h := closingApp(t, &paymentModule{owed: true}, &closingOrders{count: 3})
		store := currentStore()
		store.Status, store.ClosingReasons = tc.status, tc.reasons
		resp, err := h.GetMyStore(ctxWithStore(store), connect.NewRequest(&pb.GetMyStoreRequest{}))
		if err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		got := resp.Msg.GetClosing()
		if !slices.Equal(got.GetReasons(), tc.kinds) || got.GetUnsettledOrderCount() != 3 || got.GetCanCancel() != tc.cancel || !got.GetHasUnsettledPayouts() {
			t.Errorf("%s：closing=%v", name, got)
		}
	}
}

func TestGetMyStoreHasNoClosingForAnActiveStore(t *testing.T) {
	h := closingApp(t, &paymentModule{owed: true}, &closingOrders{count: 3})
	resp, err := h.GetMyStore(ctxWithStore(currentStore()), connect.NewRequest(&pb.GetMyStoreRequest{}))
	if err != nil || resp.Msg.GetClosing() != nil {
		t.Fatalf("closing=%v err=%v", resp.Msg.GetClosing(), err)
	}
}

func TestGetMyStoreFailsWhenTheOpenOrdersCannotBeCounted(t *testing.T) {
	h := closingApp(t, &paymentModule{}, &closingOrders{err: errors.New("down")})
	store := currentStore()
	store.Status = model.Closing
	if _, err := h.GetMyStore(ctxWithStore(store), connect.NewRequest(&pb.GetMyStoreRequest{})); err == nil {
		t.Fatal("筆數讀不到時不能回報 0")
	}
}

func TestCancelMyStoreClosingWithdrawsForTheCallersAccount(t *testing.T) {
	m := &closingModule{}
	h := mustApp(t, m, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}))
	resp, err := h.CancelMyStoreClosing(ctxWithStore(currentStore()), connect.NewRequest(&pb.CancelMyStoreClosingRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.cancelled, []ids.AccountID{idfixture.Account(7)}) || resp.Msg.GetStore().GetStatus() != pb.StoreStatus_STORE_STATUS_ACTIVE {
		t.Fatalf("cancelled=%v store=%v", m.cancelled, resp.Msg.GetStore())
	}
}

func TestAdminStoreListsEveryClosingReason(t *testing.T) {
	measure := ids.New[ids.MeasureID](uuid.New)
	out, err := newTestAdmin(&fakeAdminModule{}).toStore(model.Store{Status: model.Closing, ClosingReasons: []model.ClosingReason{
		{Kind: model.ClosedByDeletion}, {Kind: model.ClosedByTermination, SourceID: measure},
	}})
	if err != nil {
		t.Fatal(err)
	}
	got := out.GetClosingReasons()
	if len(got) != 2 || got[0].GetCloser() != adminpb.StoreCloser_STORE_CLOSER_ACCOUNT_DELETION || got[0].GetMeasureId() != "" ||
		got[1].GetCloser() != adminpb.StoreCloser_STORE_CLOSER_TERMINATION || got[1].GetMeasureId() != measure.String() {
		t.Fatalf("closing_reasons=%v", got)
	}
}

func TestTheTerminationOptionSaysWhetherUnshippedOrdersAreCancelledByDefault(t *testing.T) {
	for ground, want := range map[model.TerminationGround]bool{
		model.GroundFraud: true, model.GroundFoodSafetyIncident: true, model.GroundPlatformSecurity: true, model.GroundLicenseRevoked: true,
		model.GroundBankruptcy: false, model.GroundNotice: false, model.GroundLinkedAccount: false,
	} {
		if got := measurepb.ToTerminationOption(moderation.TerminationEffect{Ground: ground}).GetCancelUnshippedOrdersDefault(); got != want {
			t.Errorf("%s：%v", ground, got)
		}
	}
}
