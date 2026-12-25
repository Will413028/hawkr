package model

import (
	"errors"
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

var (
	adrWhitelist = []Capability{
		CapAccountSelfRead, CapOrderFulfill, CapOrderContract, CapChatSend, CapChatRead,
		CapNotification, CapContentContract, CapAccountClose, CapPayoutSetup,
	}
	businessCapabilities = []Capability{CapStorefrontWrite, CapProductManage, CapMarketing}
)

func conditionsOf(status Status, kyc bool) Conditions {
	return Conditions{
		Derived: true, Active: status != Closed, NotClosing: status != Closing, KYCApproved: kyc, TransfersActive: kyc,
		StoreName: true, Logo: true, Address: true,
	}
}

func fullStore(status Status, suspended bool) Store {
	return Store{Status: status, Sanctions: sanctionsOf(suspended), Conditions: conditionsOf(status, true)}
}

func withoutKYC(s Store) Store {
	s.Conditions.TransfersActive = false
	return s
}

func statusOf(t *testing.T, statuses []CapabilityStatus, c Capability) CapabilityStatus {
	t.Helper()
	for _, st := range statuses {
		if st.Capability == c {
			return st
		}
	}
	t.Fatalf("no status for %s in %v", c, statuses)
	return CapabilityStatus{}
}

func TestCapabilitiesOfReportsEveryCapabilityConsistently(t *testing.T) {
	stores := map[string]Store{
		"active": fullStore(Active, false), "suspended": fullStore(Active, true),
		"pending": fullStore(Closing, false), "pending suspended": fullStore(Closing, true),
		"closed": fullStore(Closed, false), "bare": {Status: Active}, "no kyc": withoutKYC(fullStore(Active, false)),
	}
	order := Requirements()
	for name, s := range stores {
		got := CapabilitiesOf(s)
		if len(got) != len(AllCapabilities()) {
			t.Fatalf("%s: %d statuses", name, len(got))
		}
		for i, st := range got {
			if st.Capability != AllCapabilities()[i] {
				t.Fatalf("%s: position %d is %s", name, i, st.Capability)
			}
			if st.Active != (len(st.Missing) == 0) {
				t.Fatalf("%s: %s active=%v missing=%v", name, st.Capability, st.Active, st.Missing)
			}
			if !slices.IsSortedFunc(st.Missing, func(a, b Requirement) int { return slices.Index(order, a) - slices.Index(order, b) }) {
				t.Fatalf("%s: %s missing %v is not in requirement order", name, st.Capability, st.Missing)
			}
		}
	}
}

func TestCapabilitiesOfActiveStoreEnablesEveryAction(t *testing.T) {
	got := CapabilitiesOf(fullStore(Active, false))
	for _, c := range Capabilities() {
		if st := statusOf(t, got, c); !st.Active {
			t.Fatalf("%s = %+v", c, st)
		}
	}
}

func TestCapabilitiesOfSuspendedKeepsOnlyTheWhitelist(t *testing.T) {
	{
		s := fullStore(Active, true)
		got := CapabilitiesOf(s)
		active := ActiveCapabilities(got)
		want := slices.Clone(adrWhitelist)
		slices.Sort(active)
		slices.Sort(want)
		if !slices.Equal(active, want) {
			t.Fatalf("active=%v want the ADR whitelist %v", active, want)
		}
		for _, c := range Capabilities() {
			if st := statusOf(t, got, c); !st.Active && !slices.Equal(st.Missing, []Requirement{RequirementNotSuspended}) {
				t.Fatalf("%s missing=%v", c, st.Missing)
			}
		}
	}
}

func TestCapabilitiesOfPendingDeletionWithholdsBusinessCapabilitiesAndClose(t *testing.T) {
	s := fullStore(Closing, false)
	got := CapabilitiesOf(s)
	for _, c := range Capabilities() {
		st := statusOf(t, got, c)
		denied := slices.Contains(businessCapabilities, c) || c == CapAccountClose
		if denied && (st.Active || !slices.Equal(st.Missing, []Requirement{RequirementNotClosing})) {
			t.Fatalf("%s = %+v", c, st)
		}
		if !denied && !st.Active {
			t.Fatalf("%s = %+v", c, st)
		}
	}
	both := ActiveCapabilities(CapabilitiesOf(fullStore(Closing, true)))
	if slices.Contains(both, CapAccountClose) || !slices.Contains(both, CapOrderFulfill) {
		t.Fatalf("pending and suspended=%v", both)
	}
}

func TestCapabilitiesOfClosedStoreHasNoCapability(t *testing.T) {
	for _, st := range CapabilitiesOf(fullStore(Closed, false)) {
		if st.Active || !slices.Equal(st.Missing[:1], []Requirement{RequirementActive}) {
			t.Fatalf("closed: %+v", st)
		}
	}
}

func TestPublicListingMirrorsMissingExposure(t *testing.T) {
	variants := []Store{
		fullStore(Active, false), fullStore(Closing, false), fullStore(Closed, false), withoutKYC(fullStore(Active, false)),
		fullStore(Active, true), {Status: Active, Sanctions: NoSanctions()}, {Status: Closing, Sanctions: sanctionsOf(true)},
	}
	for _, drop := range []func(*Conditions){
		func(c *Conditions) { c.StoreName = false }, func(c *Conditions) { c.Logo = false }, func(c *Conditions) { c.Address = false },
	} {
		s := fullStore(Active, false)
		drop(&s.Conditions)
		variants = append(variants, s)
	}
	for i, s := range variants {
		st := statusOf(t, CapabilitiesOf(s), CapPublicListing)
		want := MissingExposure(s)
		if !slices.Equal(st.Missing, want) || st.Active != (len(want) == 0) {
			t.Fatalf("store %d: status=%+v MissingExposure=%v", i, st, want)
		}
	}
	if got := MissingExposure(variants[len(variants)-1]); !slices.Equal(got, []Requirement{RequirementAddress}) {
		t.Fatalf("missing town code: %v", got)
	}
}

func TestPublicListingIsAStatusNotAnAction(t *testing.T) {
	if slices.Contains(Capabilities(), CapPublicListing) || !slices.Contains(AllCapabilities(), CapPublicListing) {
		t.Fatal("PUBLIC_LISTING must be in AllCapabilities only")
	}
	approved := CapabilitiesOf(fullStore(Active, false))
	if !statusOf(t, approved, CapPublicListing).Active || slices.Contains(ActiveCapabilities(approved), CapPublicListing) {
		t.Fatalf("active capabilities leak the status: %v", ActiveCapabilities(approved))
	}
	if err := Authorize(uitext.ZhTW, fullStore(Active, false), CapPublicListing); err == nil {
		t.Fatal("PUBLIC_LISTING authorized")
	}
	if err := Authorize(uitext.ZhTW, fullStore(Active, false), Capability("CAP_NOPE")); err == nil {
		t.Fatal("unknown capability authorized")
	}
}

func TestStoreCanAgreesWithCapabilitiesOf(t *testing.T) {
	for _, s := range []Store{
		fullStore(Active, false), fullStore(Active, true), fullStore(Closing, false), fullStore(Closed, false),
		withoutKYC(fullStore(Active, false)), {Status: Active, Sanctions: NoSanctions()},
	} {
		got := CapabilitiesOf(s)
		for _, c := range Capabilities() {
			if want := statusOf(t, got, c).Active; s.Can(c) != want {
				t.Fatalf("%+v/%s: Can=%v want %v", s.Conditions, c, s.Can(c), want)
			}
		}
	}
}

func errorOf(t *testing.T, err error) *apperr.Error {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("not an apperr: %v", err)
	}
	return ae
}

func TestAuthorizeDenialsCarryTheirReason(t *testing.T) {
	{
		ae := errorOf(t, Authorize(uitext.ZhTW, fullStore(Active, true), CapStorefrontWrite))
		if ae.Kind() != apperr.KindPermissionDenied || ae.Reason != apperr.ReasonSellerSuspended || len(ae.Metadata) != 0 {
			t.Fatalf("%+v", ae)
		}
	}
	cases := []struct {
		name string
		s    Store
		c    Capability
		want string
	}{
		{"pending deletion", fullStore(Closing, false), CapStorefrontWrite, "NOT_CLOSING"},
		{"pending deletion close", fullStore(Closing, false), CapAccountClose, "NOT_CLOSING"},
	}
	for _, tc := range cases {
		ae := errorOf(t, Authorize(uitext.ZhTW, tc.s, tc.c))
		if ae.Kind() != apperr.KindFailedPrecondition || ae.Reason != apperr.ReasonSellerRequirementMissing || ae.Metadata[MissingRequirementsMetadataKey] != tc.want {
			t.Errorf("%s: kind=%v reason=%v metadata=%v want %q", tc.name, ae.Kind(), ae.Reason, ae.Metadata, tc.want)
		}
	}
	if ae := errorOf(t, Authorize(uitext.ZhTW, fullStore(Closed, true), CapStorefrontWrite)); ae.Kind() != apperr.KindNotFound || ae.Reason != (apperr.Reason{}) {
		t.Fatalf("closed: %+v", ae)
	}
}

func TestStoreWithoutDerivedConditionsHasNoCapability(t *testing.T) {
	s := Store{Status: Active, Sanctions: NoSanctions()}
	err := Authorize(uitext.ZhTW, s, CapOrderFulfill)
	var ae *apperr.Error
	if err == nil || errors.As(err, &ae) {
		t.Fatalf("Authorize without conditions = %v", err)
	}
	for _, st := range CapabilitiesOf(s) {
		want := slices.DeleteFunc(Needs(st.Capability), func(r Requirement) bool { return r == RequirementNotSuspended })
		if st.Active || !slices.Equal(st.Missing, want) {
			t.Fatalf("%s = %+v", st.Capability, st)
		}
	}
	if s.Can(CapOrderFulfill) {
		t.Fatal("Can without conditions")
	}
}

func TestNeedsTableDerivesTheWhitelistAndKYCDependency(t *testing.T) {
	got, want := GrantedWhenSuspended(), slices.Clone(adrWhitelist)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("whitelist=%v want %v", got, want)
	}
	for _, c := range AllCapabilities() {
		if want, got := c == CapPublicListing, slices.Contains(Needs(c), RequirementOnboardingComplete); got != want {
			t.Errorf("%s needs ONBOARDING_COMPLETE=%v", c, got)
		}
		if len(Needs(c)) == 0 || Needs(c)[0] != RequirementActive {
			t.Errorf("%s needs %v: every capability needs STORE_ACTIVE", c, Needs(c))
		}
	}
	if !slices.Equal(Needs(CapPublicListing), Requirements()) {
		t.Fatalf("PUBLIC_LISTING needs %v", Needs(CapPublicListing))
	}
	if len(needs) != len(AllCapabilities()) {
		t.Fatalf("needs has %d entries for %d capabilities", len(needs), len(AllCapabilities()))
	}
}

func TestStoreCanRejectsCapabilitiesItCannotAnswer(t *testing.T) {
	for _, c := range []Capability{CapPublicListing, Capability("CAP_NOPE")} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("Can(%s) did not panic", c)
				}
			}()
			fullStore(Active, false).Can(c)
		}()
	}
}

func TestStoreWithoutDerivedSuspensionIsTreatedAsSuspended(t *testing.T) {
	s := fullStore(Active, false)
	if s.Suspended() {
		t.Fatal("推導為沒有措施的店家不是停權")
	}
	s.Sanctions = nil
	if !s.Suspended() {
		t.Fatal("零值要視為停權")
	}
	got := CapabilitiesOf(s)
	active := ActiveCapabilities(got)
	want := slices.Clone(adrWhitelist)
	slices.Sort(active)
	slices.Sort(want)
	if !slices.Equal(active, want) {
		t.Fatalf("零值只剩白名單：active=%v want=%v", active, want)
	}
	if len(MissingExposure(s)) == 0 {
		t.Fatal("零值不可曝光")
	}
}

func sanctionsOf(suspended bool) *Sanctions {
	if !suspended {
		return NoSanctions()
	}
	return SanctionedBy(EffectiveMeasure{Basis: BasisViolation})
}
