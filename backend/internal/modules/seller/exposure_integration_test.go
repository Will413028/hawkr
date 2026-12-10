//go:build integration

package seller_test

import (
	"context"
	"slices"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/exposure"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func (f *fixture) exposable(t *testing.T) (int64, Store) {
	t.Helper()
	accountID, s := f.approvedStore(t)
	f.setPayment(t, s.StoreID, enabledSnapshot)
	cur, err := f.module.Store(context.Background(), s.StoreID)
	must(t, err)
	s, err = f.module.UpdateProfile(context.Background(), UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: cur.Version, LogoToken: f.logoToken(t, accountID), UploaderID: accountID})
	must(t, err)
	return accountID, s
}

func (f *fixture) exposed(t *testing.T, ids ...int64) []int64 {
	t.Helper()
	got, err := f.module.ExposableStores(context.Background(), ids)
	must(t, err)
	out := make([]int64, 0, len(got))
	for _, e := range got {
		out = append(out, e.StoreID)
	}
	return out
}

func TestExposableStoresReturnsAStoreMeetingEveryCondition(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.exposable(t)
	got, err := f.module.ExposableStores(context.Background(), []int64{s.StoreID})
	must(t, err)
	if len(got) != 1 || got[0].StoreID != s.StoreID || !got[0].PublishedAt.Equal(f.now) {
		t.Fatalf("got=%+v, want PublishedAt %v", got, f.now)
	}
}

func (f *fixture) logoed(t *testing.T, accountID int64, s Store) {
	t.Helper()
	cur, err := f.module.Store(context.Background(), s.StoreID)
	must(t, err)
	_, err = f.module.UpdateProfile(context.Background(), UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: cur.Version, LogoToken: f.logoToken(t, accountID), UploaderID: accountID})
	must(t, err)
}

func (f *fixture) publishedAt(t *testing.T, storeID int64) time.Time {
	t.Helper()
	got, err := f.module.ExposableStores(context.Background(), []int64{storeID})
	must(t, err)
	if len(got) != 1 {
		t.Fatalf("store %d not exposable: %+v", storeID, got)
	}
	return got[0].PublishedAt
}

func TestPublishedAtStartsWhenTheStoreFirstBecomesExposable(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID, s := f.approvedStore(t)
	f.setPayment(t, s.StoreID, enabledSnapshot)
	approved := f.now
	f.now = approved.Add(60 * 24 * time.Hour)
	f.stampFirstExposed(t)
	if at := f.firstExposedAt(t, s.StoreID); at != nil {
		t.Fatalf("還沒有 logo 不該被記下：%v", at)
	}
	f.logoed(t, accountID, s)
	logoAt := f.now
	if got := f.publishedAt(t, s.StoreID); !got.Equal(logoAt) || !got.After(approved) {
		t.Fatalf("PublishedAt=%v, want the logo time %v (approved %v)", got, logoAt, approved)
	}
	if at := f.firstExposedAt(t, s.StoreID); at == nil || !at.Equal(logoAt) {
		t.Fatalf("first_exposed_at=%v, want the write that made the store exposable (%v)", at, logoAt)
	}
	f.now = f.now.Add(time.Hour)
	f.stampFirstExposed(t)
	f.now = f.now.Add(10 * 24 * time.Hour)
	f.setPayment(t, s.StoreID, rejectedSnapshot)
	f.now = f.now.Add(24 * time.Hour)
	f.setPayment(t, s.StoreID, enabledSnapshot)
	if got := f.publishedAt(t, s.StoreID); !got.Equal(logoAt) {
		t.Fatalf("PublishedAt=%v moved after reject and re-approval, want %v", got, logoAt)
	}
}

func TestConcurrentWritesThatTogetherExposeAStoreStampItsFirstExposure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	accountID, s := f.approvedStore(t)
	f.setPayment(t, s.StoreID, rejectedSnapshot)

	stampedByWriter := make(chan struct{})
	release := make(chan struct{})
	writer := make(chan error, 1)
	go func() {
		writer <- f.db.InTx(ctx, func(ctx context.Context) error {
			if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.payout_capabilities SET transfers_active = true WHERE store_id = $1", s.StoreID); err != nil {
				return err
			}
			if err := exposure.StampFirstExposed(ctx, store.New(f.db.Conn(ctx)), f.now, s.StoreID); err != nil {
				return err
			}
			close(stampedByWriter)
			<-release
			return nil
		})
	}()
	select {
	case <-stampedByWriter:
	case err := <-writer:
		t.Fatalf("writer ended before stamping: %v", err)
	}

	logo := make(chan struct{})
	go func() {
		defer close(logo)
		f.logoed(t, accountID, s)
	}()
	deadline := time.Now().Add(15 * time.Second)
waiting:
	for {
		select {
		case <-logo:
			break waiting
		default:
		}
		if f.count(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'") > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(release)
	must(t, <-writer)
	<-logo

	if at := f.firstExposedAt(t, s.StoreID); at == nil || !at.Equal(f.now) {
		t.Fatalf("first_exposed_at=%v, want %v: each write computed exposure from input the other had not committed", at, f.now)
	}
}

func TestPublishedAtIsTheReadTimeUntilStampedThenTheStamp(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	_, s := f.exposable(t)
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET first_exposed_at = NULL WHERE store_id = $1", s.StoreID)
	must(t, err)
	first := f.now
	f.now = first.Add(5 * time.Minute)
	if got := f.publishedAt(t, s.StoreID); !got.Equal(f.now) {
		t.Fatalf("unstamped PublishedAt=%v, want the read time %v", got, f.now)
	}
	f.stampFirstExposed(t)
	stamped := f.now
	f.now = f.now.Add(24 * time.Hour)
	if got := f.publishedAt(t, s.StoreID); !got.Equal(stamped) {
		t.Fatalf("stamped PublishedAt=%v, want %v", got, stamped)
	}
}

func TestExposableStoresExcludesEachFailingCondition(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	cases := map[string]func(t *testing.T, f *fixture) int64{
		"pending deletion": func(t *testing.T, f *fixture) int64 {
			_, s := f.exposable(t)
			must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.BeginDeletion(ctx, s.StoreID) }))
			return s.StoreID
		},
		"closed": func(t *testing.T, f *fixture) int64 {
			accountID, s := f.exposable(t)
			_, err := f.module.CloseCurrent(ctx, accountID)
			must(t, err)
			return s.StoreID
		},
		"admin suspension": func(t *testing.T, f *fixture) int64 {
			_, s := f.exposable(t)
			f.suspend(t, s.StoreID)
			return s.StoreID
		},
		"governance suspension": func(t *testing.T, f *fixture) int64 {
			_, s := f.exposable(t)
			ends := f.now.Add(30 * 24 * time.Hour)
			f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
			return s.StoreID
		},
		"kyc not approved": func(t *testing.T, f *fixture) int64 {
			accountID, s := f.open(t)
			d := f.savedDraft(t, kycDraft(accountID))
			_, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
			must(t, err)
			cur, err := f.module.Store(ctx, s.StoreID)
			must(t, err)
			_, err = f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: cur.Version, LogoToken: f.logoToken(t, accountID), UploaderID: accountID})
			must(t, err)
			return s.StoreID
		},
		"no kyc application": func(t *testing.T, f *fixture) int64 {
			accountID, s := f.open(t)
			_, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version, LogoToken: f.logoToken(t, accountID), UploaderID: accountID})
			must(t, err)
			return s.StoreID
		},
		"kyc approved but payment account not enabled": func(t *testing.T, f *fixture) int64 {
			accountID, s := f.approvedStore(t)
			cur, err := f.module.Store(ctx, s.StoreID)
			must(t, err)
			_, err = f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: cur.Version, LogoToken: f.logoToken(t, accountID), UploaderID: accountID})
			must(t, err)
			return s.StoreID
		},
		"missing logo": func(t *testing.T, f *fixture) int64 {
			_, s := f.approvedStore(t)
			f.setPayment(t, s.StoreID, enabledSnapshot)
			return s.StoreID
		},
		"missing town code": func(t *testing.T, f *fixture) int64 {
			_, s := f.exposable(t)
			_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET town_code = NULL, address_detail = NULL WHERE store_id = $1", s.StoreID)
			must(t, err)
			cur, err := f.module.Store(ctx, s.StoreID)
			must(t, err)
			_, err = f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: cur.Version, Prize: ptr("優良農民")})
			must(t, err)
			return s.StoreID
		},
	}
	for name, setupCase := range cases {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			_, healthy := f.exposable(t)
			failing := setupCase(t, f)
			if got := f.exposed(t, healthy.StoreID, failing); !slices.Equal(got, []int64{healthy.StoreID}) {
				t.Fatalf("exposed=%v, want only the healthy store %d (failing store %d)", got, healthy.StoreID, failing)
			}
		})
	}
}

func TestExposableAgainAfterTheSuspensionEndsOrIsLifted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	_, s := f.exposable(t)
	ends := f.now.Add(30 * 24 * time.Hour)
	f.violate(t, s.StoreID, SeverityHigh, MeasureSuspension, &ends)
	if got := f.exposed(t, s.StoreID); len(got) != 0 {
		t.Fatalf("suspended store exposed: %v", got)
	}
	f.now = ends
	if got := f.exposed(t, s.StoreID); !slices.Equal(got, []int64{s.StoreID}) {
		t.Fatalf("expired suspension still hides the store: %v", got)
	}
	f.now = f.now.Add(time.Hour)
	admin := f.suspend(t, s.StoreID)
	if got := f.exposed(t, s.StoreID); len(got) != 0 {
		t.Fatalf("admin-suspended store exposed: %v", got)
	}
	_, err := f.lift(ctx, admin)
	must(t, err)
	if got := f.exposed(t, s.StoreID); !slices.Equal(got, []int64{s.StoreID}) {
		t.Fatalf("lifted suspension still hides the store: %v", got)
	}
}

func TestClosedStintWithAnActiveSuspensionIsNotExposable(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID, first := f.exposable(t)
	f.suspend(t, first.StoreID)
	_, err := f.module.CloseCurrent(context.Background(), accountID)
	must(t, err)
	if got := f.exposed(t, first.StoreID); len(got) != 0 {
		t.Fatalf("closed stint exposed: %v", got)
	}
}

func TestExposableStoresIgnoresUnknownAndDuplicateIDsAndKeepsInputOrder(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, a := f.exposable(t)
	_, b := f.exposable(t)
	got := f.exposed(t, b.StoreID, 999999, a.StoreID, b.StoreID)
	if !slices.Equal(got, []int64{b.StoreID, a.StoreID}) {
		t.Fatalf("exposed=%v, want [%d %d]", got, b.StoreID, a.StoreID)
	}
	if got := f.exposed(t, 999999); len(got) != 0 {
		t.Fatalf("unknown id exposed: %v", got)
	}
	if got := f.exposed(t); len(got) != 0 {
		t.Fatalf("empty input: %v", got)
	}
}

func TestExposableStoresValidatesTheBatch(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	for name, ids := range map[string][]int64{
		"zero id":     {1, 0},
		"negative id": {-5},
		"too many":    make([]int64, MaxBatchSize+1),
	} {
		if _, err := f.module.ExposableStores(ctx, ids); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("%s: err=%v", name, err)
		}
	}
	full := make([]int64, MaxBatchSize)
	for i := range full {
		full[i] = int64(i + 1)
	}
	if _, err := f.module.ExposableStores(ctx, full); err != nil {
		t.Fatalf("a full batch must be accepted: %v", err)
	}
}

func TestPublicListingAgreesWithExposableStores(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	statuses := func(s Store) []CapabilityStatus {
		t.Helper()
		cur, err := f.module.Store(ctx, s.StoreID)
		must(t, err)
		got := CapabilitiesOf(cur)
		return got
	}
	missing := func(s Store) []Requirement {
		t.Helper()
		var listing CapabilityStatus
		for _, st := range statuses(s) {
			if st.Capability == CapPublicListing {
				listing = st
			}
		}
		if exposed := slices.Contains(f.exposed(t, s.StoreID), s.StoreID); exposed != (len(listing.Missing) == 0) || exposed != listing.Active {
			t.Fatalf("public listing=%+v but exposable=%v", listing, exposed)
		}
		return listing.Missing
	}
	_, fresh := f.open(t)
	if got := missing(fresh); !slices.Equal(got, []Requirement{RequirementOnboardingComplete, RequirementLogo}) {
		t.Fatalf("fresh store missing=%v", got)
	}
	_, s := f.exposable(t)
	if got := missing(s); len(got) != 0 {
		t.Fatalf("exposable store missing=%v", got)
	}
	f.suspend(t, s.StoreID)
	if got := missing(s); !slices.Equal(got, []Requirement{RequirementNotSuspended}) {
		t.Fatalf("suspended store missing=%v", got)
	}
}

func TestPublicListingReportsAStoreThatIsWaitingForDeletion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	_, s := f.exposable(t)
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.BeginDeletion(ctx, s.StoreID) }))
	cur, err := f.module.Store(ctx, s.StoreID)
	must(t, err)
	got := CapabilitiesOf(cur)
	for _, st := range got {
		if st.Capability == CapPublicListing {
			if st.Active || !slices.Equal(st.Missing, []Requirement{RequirementNotPendingDeletion}) {
				t.Fatalf("public listing=%+v", st)
			}
		} else if slices.Contains([]Capability{CapProductManage, CapAccountClose}, st.Capability) {
			if st.Active || !slices.Equal(st.Missing, []Requirement{RequirementNotPendingDeletion}) {
				t.Fatalf("%s=%+v", st.Capability, st)
			}
		}
	}
}

func TestEachWriteThatMakesAStoreExposableStampsItsFirstExposure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	clear := func(t *testing.T, f *fixture, storeID int64) {
		t.Helper()
		_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET first_exposed_at = NULL WHERE store_id = $1", storeID)
		must(t, err)
	}
	cases := map[string]func(t *testing.T, f *fixture) int64{
		"suspension lifted": func(t *testing.T, f *fixture) int64 {
			_, s := f.exposable(t)
			m := f.suspend(t, s.StoreID)
			clear(t, f, s.StoreID)
			f.now = f.now.Add(time.Hour)
			_, err := f.lift(ctx, m)
			must(t, err)
			return s.StoreID
		},
		"kyc approved": func(t *testing.T, f *fixture) int64 {
			accountID, s, sub := f.submitted(t)
			f.logoed(t, accountID, s)
			_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO seller.payout_capabilities (store_id, provider, transfers_active, updated_at)
				VALUES ($1, 'fake', true, $2)
				ON CONFLICT (store_id) DO UPDATE SET transfers_active = true`, s.StoreID, f.now)
			must(t, err)
			f.now = f.now.Add(time.Hour)
			must(t, approve(f, sub))
			return s.StoreID
		},
		"transfers enabled": func(t *testing.T, f *fixture) int64 {
			accountID, s := f.approvedStore(t)
			f.setPayment(t, s.StoreID, rejectedSnapshot)
			f.logoed(t, accountID, s)
			f.now = f.now.Add(time.Hour)
			f.setPayment(t, s.StoreID, enabledSnapshot)
			return s.StoreID
		},
		"logo uploaded": func(t *testing.T, f *fixture) int64 {
			accountID, s := f.approvedStore(t)
			f.setPayment(t, s.StoreID, enabledSnapshot)
			f.now = f.now.Add(time.Hour)
			f.logoed(t, accountID, s)
			return s.StoreID
		},
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			storeID := run(t, f)
			if at := f.firstExposedAt(t, storeID); at == nil || !at.Equal(f.now) {
				t.Fatalf("first_exposed_at=%v, want the write's time %v without the periodic job", at, f.now)
			}
		})
	}
}
