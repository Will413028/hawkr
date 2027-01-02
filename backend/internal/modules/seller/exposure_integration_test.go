//go:build integration

package seller_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) exposable(t *testing.T) (ids.AccountID, Store) {
	t.Helper()
	accountID, s := f.approvedStore(t)
	f.setPayment(t, s.StoreID, enabledSnapshot)
	cur, err := f.module.Store(context.Background(), s.StoreID)
	must(t, err)
	s, err = f.module.UpdateProfile(context.Background(), UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: cur.Version, LogoToken: f.logoToken(t, accountID), UploaderID: accountID}, nil)
	must(t, err)
	return accountID, s
}

func (f *fixture) exposed(t *testing.T, ids ...ids.StoreID) []ids.StoreID {
	t.Helper()
	return sellerfixture.Exposed(t, f.module, ids...)
}

func TestExposableStoresReturnsAStoreMeetingEveryCondition(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.exposable(t)
	got, err := f.module.ExposableStores(context.Background(), []ids.StoreID{s.StoreID})
	must(t, err)
	if len(got) != 1 || got[0].StoreID != s.StoreID || !got[0].PublishedAt.Equal(f.now) {
		t.Fatalf("got=%+v, want PublishedAt %v", got, f.now)
	}
}

func (f *fixture) logoed(t *testing.T, accountID ids.AccountID, s Store) {
	t.Helper()
	cur, err := f.module.Store(context.Background(), s.StoreID)
	must(t, err)
	_, err = f.module.UpdateProfile(context.Background(), UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: cur.Version, LogoToken: f.logoToken(t, accountID), UploaderID: accountID}, nil)
	must(t, err)
}

func (f *fixture) publishedAt(t *testing.T, storeID ids.StoreID) time.Time {
	t.Helper()
	got, err := f.module.ExposableStores(context.Background(), []ids.StoreID{storeID})
	must(t, err)
	if len(got) != 1 {
		t.Fatalf("store %s not exposable: %+v", storeID, got)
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
	f.stampFirstExposed(t)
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
	cases := map[string]func(t *testing.T, f *fixture) ids.StoreID{
		"pending deletion": func(t *testing.T, f *fixture) ids.StoreID {
			_, s := f.exposable(t)
			must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.BeginDeletion(ctx, s.StoreID) }))
			return s.StoreID
		},
		"closed": func(t *testing.T, f *fixture) ids.StoreID {
			accountID, s := f.exposable(t)
			_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
			must(t, err)
			return s.StoreID
		},
		"admin suspension": func(t *testing.T, f *fixture) ids.StoreID {
			_, s := f.exposable(t)
			f.suspend(t, s.StoreID)
			return s.StoreID
		},
		"governance suspension": func(t *testing.T, f *fixture) ids.StoreID {
			_, s := f.exposable(t)
			ends := f.now.Add(30 * 24 * time.Hour)
			f.violate(t, s.StoreID, &ends)
			return s.StoreID
		},
		"kyc not approved": func(t *testing.T, f *fixture) ids.StoreID {
			accountID, s := f.open(t)
			d := f.savedDraft(t, kycDraft(accountID))
			_, err := f.module.SubmitKYC(ctx, SubmitKYCInput{AcceptedAgreements: CurrentKYCAcceptances(), AccountID: accountID, ExpectedVersion: d.Version})
			must(t, err)
			cur, err := f.module.Store(ctx, s.StoreID)
			must(t, err)
			_, err = f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: cur.Version, LogoToken: f.logoToken(t, accountID), UploaderID: accountID}, nil)
			must(t, err)
			return s.StoreID
		},
		"no kyc application": func(t *testing.T, f *fixture) ids.StoreID {
			accountID, s := f.open(t)
			_, err := f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: s.Version, LogoToken: f.logoToken(t, accountID), UploaderID: accountID}, nil)
			must(t, err)
			return s.StoreID
		},
		"kyc approved but payment account not enabled": func(t *testing.T, f *fixture) ids.StoreID {
			accountID, s := f.approvedStore(t)
			cur, err := f.module.Store(ctx, s.StoreID)
			must(t, err)
			_, err = f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: cur.Version, LogoToken: f.logoToken(t, accountID), UploaderID: accountID}, nil)
			must(t, err)
			return s.StoreID
		},
		"missing logo": func(t *testing.T, f *fixture) ids.StoreID {
			_, s := f.approvedStore(t)
			f.setPayment(t, s.StoreID, enabledSnapshot)
			return s.StoreID
		},
		"missing town code": func(t *testing.T, f *fixture) ids.StoreID {
			_, s := f.exposable(t)
			_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET region_code = NULL, postal_code = NULL, administrative_area = NULL, locality = NULL, address_line1 = NULL, address_line2 = NULL WHERE store_id = $1", s.StoreID)
			must(t, err)
			cur, err := f.module.Store(ctx, s.StoreID)
			must(t, err)
			_, err = f.module.UpdateProfile(ctx, UpdateProfileInput{StoreID: s.StoreID, ExpectedVersion: cur.Version, Prize: ptr("優良農民")}, nil)
			must(t, err)
			return s.StoreID
		},
	}
	for name, setupCase := range cases {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			_, healthy := f.exposable(t)
			failing := setupCase(t, f)
			if got := f.exposed(t, healthy.StoreID, failing); !slices.Equal(got, []ids.StoreID{healthy.StoreID}) {
				t.Fatalf("exposed=%v, want only the healthy store %s (failing store %s)", got, healthy.StoreID, failing)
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
	f.violate(t, s.StoreID, &ends)
	if got := f.exposed(t, s.StoreID); len(got) != 0 {
		t.Fatalf("suspended store exposed: %v", got)
	}
	f.now = ends
	if got := f.exposed(t, s.StoreID); !slices.Equal(got, []ids.StoreID{s.StoreID}) {
		t.Fatalf("expired suspension still hides the store: %v", got)
	}
	f.now = f.now.Add(time.Hour)
	admin := f.suspend(t, s.StoreID)
	if got := f.exposed(t, s.StoreID); len(got) != 0 {
		t.Fatalf("admin-suspended store exposed: %v", got)
	}
	_, err := f.lift(ctx, admin)
	must(t, err)
	if got := f.exposed(t, s.StoreID); !slices.Equal(got, []ids.StoreID{s.StoreID}) {
		t.Fatalf("lifted suspension still hides the store: %v", got)
	}
}

func TestClosedStintWithAnActiveSuspensionIsNotExposable(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID, first := f.exposable(t)
	f.suspend(t, first.StoreID)
	_, err := sellerfixture.Close(context.Background(), f.db, f.module, accountID)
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
	got := f.exposed(t, b.StoreID, idfixture.Store(999999), a.StoreID, b.StoreID)
	if !slices.Equal(got, []ids.StoreID{b.StoreID, a.StoreID}) {
		t.Fatalf("exposed=%v, want [%s %s]", got, b.StoreID, a.StoreID)
	}
	if got := f.exposed(t, idfixture.Store(999999)); len(got) != 0 {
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
	for name, idList := range map[string][]ids.StoreID{
		"zero id":  {idfixture.Store(1), ids.StoreID{}},
		"too many": make([]ids.StoreID, MaxBatchSize+1),
	} {
		if _, err := f.module.ExposableStores(ctx, idList); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("%s: err=%v", name, err)
		}
	}
	full := make([]ids.StoreID, MaxBatchSize)
	for i := range full {
		full[i] = idfixture.Store(int64(i + 1))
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
			if st.Active || !slices.Equal(st.Missing, []Requirement{RequirementNotClosing}) {
				t.Fatalf("public listing=%+v", st)
			}
		} else if slices.Contains([]Capability{CapProductManage, CapAccountClose}, st.Capability) {
			if st.Active || !slices.Equal(st.Missing, []Requirement{RequirementNotClosing}) {
				t.Fatalf("%s=%+v", st.Capability, st)
			}
		}
	}
}

func (f *fixture) setLogoDirectly(t *testing.T, storeID ids.StoreID) {
	t.Helper()
	ctx := context.Background()
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET logo_key = 'logo', logo_asset_id = gen_random_uuid() WHERE store_id = $1", storeID)
	must(t, err)
}

func TestFirstExposedAtIsWrittenInTheTransactionOfEachWriteThatMakesTheStoreExposable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	cases := map[string]func(t *testing.T, f *fixture) ids.StoreID{
		"logo is the last write": func(t *testing.T, f *fixture) ids.StoreID {
			_, s := f.exposable(t)
			return s.StoreID
		},
		"payment account is the last write": func(t *testing.T, f *fixture) ids.StoreID {
			accountID, s := f.approvedStore(t)
			f.logoed(t, accountID, s)
			f.setPayment(t, s.StoreID, enabledSnapshot)
			return s.StoreID
		},
		"kyc approval is the last write": func(t *testing.T, f *fixture) ids.StoreID {
			accountID, s, sub := f.submitted(t)
			f.logoed(t, accountID, s)
			_, err := f.db.Conn(ctx).Exec(ctx, "INSERT INTO seller.payout_capabilities (store_id, provider, transfers_active, updated_at) VALUES ($1, 'stripe', true, $2)", s.StoreID, f.now)
			must(t, err)
			if f.firstExposedAt(t, s.StoreID) != nil {
				t.Fatalf("還沒核准不該被記下")
			}
			must(t, approve(f, sub))
			return s.StoreID
		},
		"admin suspension lifted is the last write": func(t *testing.T, f *fixture) ids.StoreID {
			_, s := f.approvedStore(t)
			f.setPayment(t, s.StoreID, enabledSnapshot)
			admin := f.suspend(t, s.StoreID)
			f.setLogoDirectly(t, s.StoreID)
			if f.firstExposedAt(t, s.StoreID) != nil {
				t.Fatalf("停權中不該被記下")
			}
			_, err := f.lift(ctx, admin)
			must(t, err)
			return s.StoreID
		},
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			storeID := run(t, f)
			at := f.firstExposedAt(t, storeID)
			if at == nil || !at.Equal(f.now) {
				t.Fatalf("first_exposed_at=%v right after the write, want %v", at, f.now)
			}
			f.suspend(t, storeID)
			if at := f.firstExposedAt(t, storeID); at == nil {
				t.Fatalf("first_exposed_at lost after suspension")
			}
		})
	}
}

func TestFirstExposedAtSweepStampsAStoreWhoseSuspensionExpiredWithoutAnyWrite(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.approvedStore(t)
	f.setPayment(t, s.StoreID, enabledSnapshot)
	ends := f.now.Add(30 * 24 * time.Hour)
	f.violate(t, s.StoreID, &ends)
	f.setLogoDirectly(t, s.StoreID)
	if at := f.firstExposedAt(t, s.StoreID); at != nil {
		t.Fatalf("停權中不該被記下：%v", at)
	}
	f.now = ends.Add(time.Hour)
	f.stampFirstExposed(t)
	if at := f.firstExposedAt(t, s.StoreID); at == nil || !at.Equal(f.now) {
		t.Fatalf("first_exposed_at=%v, want the sweep time %v", at, f.now)
	}
}

func TestFirstExposedAtIsWrittenWhenRevokingATerminationReopensTheStore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	_, s := f.exposable(t)
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.stores SET first_exposed_at = NULL WHERE store_id = $1", s.StoreID)
	must(t, err)
	m := f.terminate(t, s.StoreID, GroundFraud)
	f.effect(t, m)
	if got := f.storeRow(t, s.StoreID); got.Status != Closed {
		t.Fatalf("終止之後要關店：%+v", got)
	}
	f.now = f.now.Add(time.Hour)
	f.revoke(t, m)
	if at := f.firstExposedAt(t, s.StoreID); at == nil || !at.Equal(f.now) {
		t.Fatalf("first_exposed_at=%v, want the reopen time %v", at, f.now)
	}
}
