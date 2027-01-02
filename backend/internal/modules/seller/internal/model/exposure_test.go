package model

import (
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestPublicStoreUpdateTimeIsTheLastPublicEditOrCreation(t *testing.T) {
	created := time.Date(2026, 10, 1, 1, 0, 0, 0, time.UTC)
	edited := created.Add(time.Hour)
	if got := PublicStoreUpdateTime(created, nil); !got.Equal(created) {
		t.Errorf("never edited: %v, want creation %v", got, created)
	}
	if got := PublicStoreUpdateTime(created, &edited); !got.Equal(edited) {
		t.Errorf("edited: %v, want %v", got, edited)
	}
}

func TestMissingExposureMapsEachConditionToItsRequirement(t *testing.T) {
	full := fullStore(Active, false)
	if got := MissingExposure(full); len(got) != 0 {
		t.Fatalf("full store missing %v", got)
	}
	cases := map[Requirement]func(*Store){
		RequirementActive:             func(s *Store) { s.Conditions.Active = false },
		RequirementNotClosing:         func(s *Store) { s.Conditions.NotClosing = false },
		RequirementNotSuspended:       func(s *Store) { s.Sanctions = sanctionsOf(true) },
		RequirementOnboardingComplete: func(s *Store) { s.Conditions.TransfersActive = false },
		RequirementStoreName:          func(s *Store) { s.Conditions.StoreName = false },
		RequirementLogo:               func(s *Store) { s.Conditions.Logo = false },
		RequirementAddress:            func(s *Store) { s.Conditions.Address = false },
	}
	if len(cases) != len(Requirements()) {
		t.Fatalf("cases cover %d of %d requirements", len(cases), len(Requirements()))
	}
	all := full
	for r, mutate := range cases {
		s := full
		mutate(&s)
		mutate(&all)
		if got := MissingExposure(s); !slices.Equal(got, []Requirement{r}) {
			t.Errorf("%s: missing=%v", r, got)
		}
	}
	if got := MissingExposure(all); !slices.Equal(got, Requirements()) {
		t.Fatalf("every condition unmet: missing=%v want %v", got, Requirements())
	}
	s := full
	s.Status, s.StoreName = Closed, ""
	if got := MissingExposure(s); len(got) != 0 {
		t.Fatalf("Go must not re-derive conditions from fields: missing=%v", got)
	}
}

func TestBatchIDs(t *testing.T) {
	if err := BatchIDs[uuid.UUID](nil); err != nil {
		t.Fatalf("empty: %v", err)
	}
	if err := BatchIDs([]uuid.UUID{idfixture.Store(1).UUID(), uuid.Nil()}); err == nil {
		t.Fatal("non-positive id accepted")
	}
	if err := BatchIDs(make([]uuid.UUID, MaxBatchSize+1)); err == nil {
		t.Fatal("oversized batch accepted")
	}
	ids := make([]ids.StoreID, MaxBatchSize)
	for i := range ids {
		ids[i] = idfixture.Store(int64(i + 1))
	}
	if err := BatchIDs(ids); err != nil {
		t.Fatalf("max batch: %v", err)
	}
}
