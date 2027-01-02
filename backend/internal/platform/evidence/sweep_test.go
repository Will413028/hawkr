package evidence_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/evidence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type registry struct {
	calls    *[]string
	refuse   error
	heldIDs  []uuid.UUID
	accounts []ids.AccountID
	released *[]uuid.UUID
}

func (r registry) CheckPlacement(context.Context, string, uuid.UUID, string) error {
	*r.calls = append(*r.calls, "check")
	return r.refuse
}

func (r registry) Place(context.Context, string, uuid.UUID, string) error {
	*r.calls = append(*r.calls, "place")
	return nil
}

func (r registry) UnheldForClearing(_ context.Context, _ string, ids []uuid.UUID, _ time.Time) ([]uuid.UUID, error) {
	return slices.DeleteFunc(slices.Clone(ids), func(id uuid.UUID) bool { return slices.Contains(r.heldIDs, id) }), nil
}

func (r registry) ReleaseSnapshots(_ context.Context, owner string, ids []uuid.UUID) error {
	if r.released != nil && owner == "social" {
		*r.released = append(*r.released, ids...)
	}
	return nil
}

func (r registry) HeldPartiesForClearing(_ context.Context, _ []ids.StoreID, accounts []ids.AccountID) (map[ids.StoreID]bool, map[ids.AccountID]bool, error) {
	held := map[ids.AccountID]bool{}
	for _, id := range accounts {
		held[id] = slices.Contains(r.accounts, id)
	}
	return nil, held, nil
}

func place(refuse, lock error, withLock bool) ([]string, error) {
	calls := []string{}
	holds := evidence.Holds[string, string]{Registry: registry{calls: &calls, refuse: refuse}, Owner: "social"}
	if withLock {
		holds.Lock = func(context.Context, uuid.UUID) error {
			calls = append(calls, "lock")
			return lock
		}
	}
	err := holds.Place(context.Background(), uuid.NewV7(), "holder")
	return calls, err
}

func TestPlaceLocksTheSnapshotBeforeRegisteringTheHold(t *testing.T) {
	calls, err := place(nil, nil, true)
	if err != nil || !slices.Equal(calls, []string{"check", "lock", "place"}) {
		t.Fatalf("calls=%v err=%v", calls, err)
	}
}

func TestPlaceDoesNotRegisterAHoldForAMissingSnapshot(t *testing.T) {
	calls, err := place(nil, pgx.ErrNoRows, true)
	if apperr.KindOf(err) != apperr.KindNotFound || slices.Contains(calls, "place") {
		t.Fatalf("calls=%v err=%v", calls, err)
	}
}

func TestPlaceStopsWhenTheLockOrThePlacementCheckFails(t *testing.T) {
	boom := errors.New("boom")
	for name, c := range map[string]struct {
		refuse, lock error
		withLock     bool
		calls        []string
	}{
		"refused placement": {refuse: boom, withLock: true, calls: []string{"check"}},
		"failed lock":       {lock: boom, withLock: true, calls: []string{"check", "lock"}},
		"no lock function":  {calls: []string{}},
	} {
		calls, err := place(c.refuse, c.lock, c.withLock)
		if err == nil || !slices.Equal(calls, c.calls) {
			t.Errorf("%s: calls=%v err=%v", name, calls, err)
		}
	}
}

func TestSweepKeepsSnapshotsHeldThemselvesOrThroughAParty(t *testing.T) {
	own, party, free := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	var released []uuid.UUID
	holds := registry{heldIDs: []uuid.UUID{own}, accounts: []ids.AccountID{idfixture.Account(1007)}, released: &released}
	var deleted []uuid.UUID
	sweeper := evidence.Retention[string]{
		Registry: holds, Owner: "social", Now: time.Now,
		Gate: retention.NewBuyerGate(holds, func(_ context.Context, buyerIDs []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) {
			out := map[ids.BuyerID]ids.AccountID{}
			for _, id := range buyerIDs {
				out[id] = idfixture.Account(idfixture.Number(idfixture.Offset(id.UUID(), int64(1000))))
			}
			return out, nil
		}),
		Policy:    retention.Policy[evidence.Row]{Job: "test.cleanup_evidence_snapshots", Buyers: evidence.BuyersOf},
		SecureIDs: func([]byte) ([]ids.AssetID, error) { return nil, nil },
		Delete: func(_ context.Context, id uuid.UUID) error {
			deleted = append(deleted, id)
			return nil
		},
	}

	n, err := sweeper.SweepInTx(t.Context(), func(context.Context, time.Time, uuid.UUID, int32) ([]evidence.Row, error) {
		return []evidence.Row{{ID: own}, {ID: party, Buyers: []ids.BuyerID{idfixture.Buyer(7)}}, {ID: free, Buyers: []ids.BuyerID{idfixture.Buyer(8)}}}, nil
	})

	if err != nil || n != 1 || !slices.Equal(deleted, []uuid.UUID{free}) {
		t.Fatalf("n=%d deleted=%v err=%v, want only %v", n, deleted, err, free)
	}
	if !slices.Equal(released, []uuid.UUID{free}) {
		t.Fatalf("released=%v, want the holds of %v only", released, free)
	}
}
