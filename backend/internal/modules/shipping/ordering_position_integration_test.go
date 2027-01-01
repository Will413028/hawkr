//go:build integration

package shipping_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/shipping"
)

func descendingIDs() func() uuid.UUID {
	next := byte(0xff)
	return func() uuid.UUID {
		next--
		return uuid.UUID{0: 0xff, 6: 0x70, 8: 0x80, 15: next}
	}
}

func TestShippingOptionsAndProfilesKeepTheirPositionWhenCreatedInTheSameMillisecondWithDescendingIDs(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.exposable(t)
	std := f.standardOption(t, s.StoreID)
	f.module = New(Deps{DB: f.db, Events: f.bus, Stores: f.sellers, Now: func() time.Time { return f.now }, NewID: descendingIDs()})
	express := f.newOption(t, s.StoreID, "快遞")
	pickup := f.newOption(t, s.StoreID, "超商")
	want := []uuid.UUID{std, express.ID, pickup.ID}

	options, err := f.module.ShippingOptions(ctx, s.StoreID)
	must(t, err)
	if got := []uuid.UUID{options[0].ID, options[1].ID, options[2].ID}; !slices.Equal(got, want) {
		t.Fatalf("選項順序 = %v，預期依建立位置 %v", got, want)
	}

	zone := twZone("台灣", 60)
	rate := zone.Rates[0]
	zone.Rates = nil
	for _, id := range []uuid.UUID{pickup.ID, express.ID, std} {
		rate.OptionID = id
		zone.Rates = append(zone.Rates, rate)
	}
	var profiles []uuid.UUID
	for i, name := range []string{"一般", "大件", "冷藏"} {
		created, err := f.module.CreateShippingProfile(ctx, f.profileInput(t, s.StoreID, name, i == 0, zone))
		must(t, err)
		profiles = append(profiles, created.ID)
	}

	listed, err := f.module.ShippingProfiles(ctx, s.StoreID)
	must(t, err)
	if got := []uuid.UUID{listed[0].ID, listed[1].ID, listed[2].ID}; !slices.Equal(got, profiles) {
		t.Fatalf("設定檔順序 = %v，預期依建立位置 %v", got, profiles)
	}
	rates := listed[0].Zones[0].Rates
	if got := []uuid.UUID{rates[0].OptionID, rates[1].OptionID, rates[2].OptionID}; !slices.Equal(got, want) {
		t.Fatalf("費率順序 = %v，預期依選項位置 %v", got, want)
	}

	quote, err := f.module.QuoteStoreShippingFee(ctx, s.StoreID, []ShippingQuoteLine{
		{ShippingProfileID: &profiles[2], Quantity: 1, Subtotal: 100},
		{ShippingProfileID: &profiles[1], Quantity: 1, Subtotal: 100},
		{Quantity: 1, Subtotal: 100},
	}, taipei)
	must(t, err)
	if got := []uuid.UUID{quote.Options[0].OptionID, quote.Options[1].OptionID, quote.Options[2].OptionID}; !slices.Equal(got, want) {
		t.Fatalf("報價選項順序 = %v，預期 %v", got, want)
	}
	lines := quote.Options[0].Profiles
	if got := []uuid.UUID{lines[0].ProfileID, lines[1].ProfileID, lines[2].ProfileID}; !slices.Equal(got, profiles) {
		t.Fatalf("報價明細順序 = %v，預期依設定檔位置 %v", got, profiles)
	}
}
