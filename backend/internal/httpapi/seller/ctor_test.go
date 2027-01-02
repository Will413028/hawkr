package seller

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/blocks"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type unusedBlocking struct{}

func (unusedBlocking) ContentAuthorFor(context.Context, social.Caller, social.Target) (social.ContentAuthor, error) {
	panic("unused")
}
func (unusedBlocking) GetReview(context.Context, uuid.UUID, ids.BuyerID) (review.Review, error) {
	panic("unused")
}
func (unusedBlocking) MessageParties(context.Context, uuid.UUID) (im.ConversationParties, error) {
	panic("unused")
}
func (unusedBlocking) AccountIDByBuyerID(context.Context, ids.BuyerID) (ids.AccountID, error) {
	panic("unused")
}
func (unusedBlocking) Store(context.Context, ids.StoreID) (model.Store, error) { panic("unused") }

func unusedSources() blocks.Sources {
	return blocks.Sources{Authors: unusedBlocking{}, Reviews: unusedBlocking{}, Messages: unusedBlocking{}, Identities: blocks.Identities{Buyers: unusedBlocking{}, Stores: unusedBlocking{}}}
}

const testWebOrigin = "https://web.example.test"

func mustWebOrigin(t testing.TB) rpc.WebOrigin {
	t.Helper()
	web, err := rpc.NewWebOrigin(testWebOrigin)
	if err != nil {
		t.Fatal(err)
	}
	return web
}

func mustAgreementURL(t testing.TB, ref string) string {
	t.Helper()
	u, err := mustWebOrigin(t).URL(ref)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

type noProfileProducts struct{}

func (noProfileProducts) ShippingProfileUsage(context.Context, ids.StoreID) (map[ids.ShippingProfileID]int64, error) {
	return map[ids.ShippingProfileID]int64{}, nil
}

func mustApp(t testing.TB, m Module, followers Followers, images rpc.Images, dash Dashboard, stats *StatsSource) *App {
	t.Helper()
	shipping, ok := m.(Shipping)
	if !ok {
		shipping = &fakeModule{}
	}
	sanctions, ok := m.(Sanctions)
	if !ok {
		sanctions = &fakeModule{}
	}
	h, err := NewApp(m, rpc.Caller{}, sanctions, shipping, noProfileProducts{}, &paymentModule{}, &closingOrders{}, followers, images, dash, stats, fakeLinks{}, mustWebOrigin(t), unusedSources(), &delegationRunner{}, newMemIdem(), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

type publicBackend interface {
	PublicModule
	rpc.CallerStores
	ViewRecorder
}

func mustPublic(t testing.TB, m publicBackend, stats *StatsSource, images rpc.Images) *Public {
	t.Helper()
	h, err := NewPublic(m, rpc.NewCaller(nil, m), m, stats, images, mustWebOrigin(t))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestConstructorsRejectANilStatsSource(t *testing.T) {
	if _, err := NewApp(&fakeModule{}, rpc.Caller{}, &fakeModule{}, nil, noProfileProducts{}, &paymentModule{}, &closingOrders{}, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}), fakeLinks{}, mustWebOrigin(t), unusedSources(), &delegationRunner{}, newMemIdem(), slog.New(slog.DiscardHandler)); !errors.Is(err, ErrShippingRequired) {
		t.Errorf("NewApp 收下了 nil 的運送設定來源：%v", err)
	}
	if _, err := NewApp(&fakeModule{}, rpc.Caller{}, &fakeModule{}, &fakeModule{}, noProfileProducts{}, &paymentModule{}, &closingOrders{}, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, nil, fakeLinks{}, mustWebOrigin(t), unusedSources(), &delegationRunner{}, newMemIdem(), slog.New(slog.DiscardHandler)); err == nil {
		t.Error("NewApp 收下了 nil 的 StatsSource")
	}
	if _, err := NewApp(&fakeModule{}, rpc.Caller{}, &fakeModule{}, &fakeModule{}, noProfileProducts{}, nil, &closingOrders{}, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}), fakeLinks{}, mustWebOrigin(t), unusedSources(), &delegationRunner{}, newMemIdem(), slog.New(slog.DiscardHandler)); !errors.Is(err, ErrPaymentsRequired) {
		t.Errorf("NewApp 收下了 nil 的收款帳戶來源：%v", err)
	}
	if _, err := NewApp(&fakeModule{}, rpc.Caller{}, &fakeModule{}, &fakeModule{}, noProfileProducts{}, &paymentModule{}, nil, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}), fakeLinks{}, mustWebOrigin(t), unusedSources(), &delegationRunner{}, newMemIdem(), slog.New(slog.DiscardHandler)); !errors.Is(err, ErrClosingOrdersRequired) {
		t.Errorf("NewApp 收下了 nil 的未結訂單來源：%v", err)
	}
	if _, err := NewApp(&fakeModule{}, rpc.Caller{}, &fakeModule{}, &fakeModule{}, noProfileProducts{}, &paymentModule{}, &closingOrders{}, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}), fakeLinks{}, rpc.WebOrigin{}, unusedSources(), &delegationRunner{}, newMemIdem(), slog.New(slog.DiscardHandler)); !errors.Is(err, ErrWebOriginRequired) {
		t.Errorf("NewApp 收下了零值的網站網域：%v", err)
	}
	if _, err := NewApp(&fakeModule{}, rpc.Caller{}, &fakeModule{}, &fakeModule{}, noProfileProducts{}, &paymentModule{}, &closingOrders{}, nil, rpc.Images{}, Dashboard{Log: slog.New(slog.DiscardHandler)}, testStats(fakeFollowerCounts{}, fakeRatings{}), fakeLinks{}, mustWebOrigin(t), blocks.Sources{}, &delegationRunner{}, newMemIdem(), slog.New(slog.DiscardHandler)); !errors.Is(err, ErrBlockingRequired) {
		t.Errorf("NewApp 收下了缺的封鎖來源：%v", err)
	}
	if _, err := NewPublic(&fakePublic{}, rpc.Caller{}, &fakePublic{}, nil, rpc.Images{}, mustWebOrigin(t)); err == nil {
		t.Error("NewPublic 收下了 nil 的 StatsSource")
	}
	if _, err := NewPublic(&fakePublic{}, rpc.Caller{}, &fakePublic{}, testStats(fakeFollowerCounts{}, fakeRatings{}), rpc.Images{}, rpc.WebOrigin{}); err == nil {
		t.Error("NewPublic 收下了沒有設定的網站網域")
	}
	if _, err := NewStatsSource(nil, fakeRatings{}, slog.New(slog.DiscardHandler)); err == nil {
		t.Error("NewStatsSource 收下了 nil 的粉絲來源")
	}
}

type delegationRunner struct {
	store    model.Store
	denied   error
	readIDs  []string
	writes   []moddelegation.DelegatedWrite
	failures []error
	replays  int
}

func (r *delegationRunner) BeginDelegatedRead(_ context.Context, c moddelegation.DelegatedCaller, resourceID string) (moddelegation.DelegatedReadTicket, model.Store, error) {
	r.readIDs = append(r.readIDs, resourceID)
	if r.denied != nil {
		return moddelegation.DelegatedReadTicket{}, model.Store{}, r.denied
	}
	st := r.store
	st.StoreID = c.Session.Target.StoreID
	return moddelegation.DelegatedReadTicket{}, st, nil
}

func (r *delegationRunner) CompleteDelegatedRead(context.Context, moddelegation.DelegatedReadTicket) error {
	return nil
}

func (r *delegationRunner) FailDelegatedRead(context.Context, moddelegation.DelegatedReadTicket, error) error {
	return nil
}

func (r *delegationRunner) CheckDelegated(context.Context, moddelegation.DelegatedCaller) error {
	return nil
}

func (r *delegationRunner) BeginDelegatedWrite(_ context.Context, c moddelegation.DelegatedCaller, w moddelegation.DelegatedWrite) (moddelegation.DelegatedWriteTicket, model.Store, *delegatedactor.Actor, error) {
	r.writes = append(r.writes, w)
	st := r.store
	st.StoreID = c.Session.Target.StoreID
	actor := &delegatedactor.Actor{SessionID: c.Session.ID, AdminID: c.Session.Actor.AdminID, StoreID: st.StoreID, RequestID: w.RequestID.String()}
	return moddelegation.DelegatedWriteTicket{}, st, actor, nil
}

func (r *delegationRunner) CompleteDelegatedWrite(context.Context, moddelegation.DelegatedWriteTicket) error {
	return nil
}

func (r *delegationRunner) FailDelegatedWrite(_ context.Context, _ moddelegation.DelegatedWriteTicket, cause error) error {
	r.failures = append(r.failures, cause)
	return nil
}

func (r *delegationRunner) RecordDelegatedFailure(_ context.Context, _ moddelegation.DelegatedCaller, _ moddelegation.DelegatedWrite, cause error) {
	r.failures = append(r.failures, cause)
}

func (r *delegationRunner) RecordDelegatedReplay(context.Context, moddelegation.DelegatedCaller, moddelegation.DelegatedWrite) error {
	r.replays++
	return nil
}

type memIdem struct{ rows map[idempotency.Key]memRow }

type memRow struct {
	hash     string
	response []byte
}

func newMemIdem() *memIdem { return &memIdem{rows: map[idempotency.Key]memRow{}} }

func (m *memIdem) Run(ctx context.Context, key idempotency.Key, hash []byte, _ idempotency.ErrorCodec, do func(context.Context) ([]byte, error)) (idempotency.Result, error) {
	if row, ok := m.rows[key]; ok {
		if row.hash != string(hash) {
			return idempotency.Result{}, idempotency.ErrKeyReused
		}
		return idempotency.Result{Replayed: true, Response: row.response}, nil
	}
	out, err := do(ctx)
	if err != nil {
		return idempotency.Result{}, err
	}
	m.rows[key] = memRow{hash: string(hash), response: out}
	return idempotency.Result{Response: out}, nil
}
