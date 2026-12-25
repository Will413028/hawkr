//go:build integration

package buyer_test

import (
	"context"
	"strings"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

func TestProfilePartialUpdateAndPendingWrites(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	buyer := profile(t, fixture, 1)
	birth := fixture.now.AddDate(-20, 0, 0)
	buyer, err := fixture.module.UpdateProfile(ctx, UpdateProfileInput{
		BuyerID:         buyer.BuyerID,
		ExpectedVersion: buyer.Version,
		Phone:           ptr("0912345678"),
		Gender:          ptr(Female),
		BirthDate:       &birth,
		City:            ptr("臺北市"),
		Job:             ptr("工程師"),
	})
	must(t, err)
	must(t, fixture.module.BeginDeletion(ctx, buyer.BuyerID))
	buyer, err = fixture.module.ProfileByBuyerID(ctx, buyer.BuyerID)
	must(t, err)
	updated, err := fixture.module.UpdateProfile(ctx, UpdateProfileInput{
		BuyerID:         buyer.BuyerID,
		ExpectedVersion: buyer.Version,
		City:            ptr("臺南市"),
	})
	must(t, err)
	if updated.DisplayName != buyer.DisplayName || updated.Phone == nil || *updated.Phone != "0912345678" ||
		updated.Gender == nil || *updated.Gender != Female || updated.BirthDate == nil ||
		updated.City == nil || *updated.City != "臺南市" || updated.Job == nil || *updated.Job != "工程師" {
		t.Fatalf("omitted fields overwritten: %+v", updated)
	}
	updated, err = fixture.module.UpdateProfile(ctx, UpdateProfileInput{
		BuyerID:         buyer.BuyerID,
		ExpectedVersion: updated.Version,
		Phone:           ptr(""),
		Gender:          ptr(Gender("")),
		BirthDate:       ptr(time.Time{}),
		City:            ptr(""),
		Job:             ptr(""),
	})
	must(t, err)
	if count(t, fixture, "SELECT count(*) FROM buyer.buyers WHERE buyer_id=$1 AND phone IS NULL AND gender IS NULL AND birth_date IS NULL AND city IS NULL AND job IS NULL", buyer.BuyerID) != 1 {
		t.Fatal("explicit empty fields must become NULL")
	}
	_, err = fixture.module.UpdateProfile(ctx, UpdateProfileInput{
		BuyerID:         buyer.BuyerID,
		ExpectedVersion: updated.Version,
		DisplayName:     ptr(""),
	})
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("empty display name: %v", err)
	}
	address, err := fixture.module.AddAddress(ctx, addressInput(buyer.BuyerID))
	must(t, err)
	input := addressInput(buyer.BuyerID)
	input.AddressID = address.AddressID
	input.ExpectedVersion = address.Version
	input.ReceiverName = "修改收件人"
	_, err = fixture.module.UpdateAddress(ctx, input)
	must(t, err)
	must(t, fixture.module.DeleteAddress(ctx, buyer.BuyerID, address.AddressID, 0))
	must(t, fixture.module.RecordVisit(ctx, buyer.BuyerID, pid(10)))
	must(t, fixture.module.ClearVisits(ctx, buyer.BuyerID))
	must(t, fixture.module.SubscribeRestock(ctx, buyer.BuyerID, pid(10), skuOf(10)))
	must(t, fixture.module.UnsubscribeRestock(ctx, buyer.BuyerID, skuOf(10)))
	current, err := fixture.module.Profile(ctx, buyer.AccountID)
	must(t, err)
	token, _ := stageAvatar(t, fixture, buyer.AccountID)
	updatedAvatar, err := fixture.module.UpdateProfile(ctx, UpdateProfileInput{
		BuyerID:           buyer.BuyerID,
		ExpectedVersion:   current.Version,
		AvatarStagedToken: &token,
	})
	must(t, err)
	if updatedAvatar.Avatar == nil || !strings.HasPrefix(*updatedAvatar.Avatar, "public/") {
		t.Fatal(updatedAvatar)
	}
	for _, write := range []func() error{
		func() error { return fixture.module.AddFavorite(ctx, buyer.BuyerID, pid(10)) },
		func() error { return fixture.module.Follow(ctx, buyer.BuyerID, 10) },
	} {
		if err := write(); apperr.KindOf(err) != apperr.KindFailedPrecondition {
			t.Fatalf("pending favorite/follow accepted: %v", err)
		}
	}
}

func TestConcurrentProfilePatchesPreserveBothFields(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	buyer := profile(t, fixture, 1)
	ctx := context.Background()
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, patch := range []func(int64) UpdateProfileInput{
		func(v int64) UpdateProfileInput {
			return UpdateProfileInput{BuyerID: buyer.BuyerID, ExpectedVersion: v, City: ptr("臺南市")}
		},
		func(v int64) UpdateProfileInput {
			return UpdateProfileInput{BuyerID: buyer.BuyerID, ExpectedVersion: v, Job: ptr("工程師")}
		},
	} {
		go func(buildInput func(int64) UpdateProfileInput) {
			<-start
			for {
				cur, err := fixture.module.ProfileByBuyerID(ctx, buyer.BuyerID)
				if err != nil {
					results <- err
					return
				}
				_, err = fixture.module.UpdateProfile(ctx, buildInput(cur.Version))
				if err == nil {
					results <- nil
					return
				}
				if apperr.KindOf(err) != apperr.KindVersionConflict {
					results <- err
					return
				}
			}
		}(patch)
	}
	close(start)
	for range 2 {
		must(t, <-results)
	}
	updated, err := fixture.module.ProfileByBuyerID(ctx, buyer.BuyerID)
	must(t, err)
	if updated.City == nil || *updated.City != "臺南市" || updated.Job == nil || *updated.Job != "工程師" {
		t.Fatalf("lost concurrent patch: %+v", updated)
	}
}

func TestLongSuggestedNicknameAndClosedPrincipals(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	must(t, fixture.module.OnAccountCreated(ctx, identity.AccountCreated{AccountID: 1, Name: strings.Repeat("名", 101)}))
	buyer, err := fixture.module.Profile(ctx, 1)
	must(t, err)
	if buyer.DisplayName != strings.Repeat("名", 100) {
		t.Fatal("nickname was not truncated at the rune limit")
	}
	must(t, fixture.module.CloseForDeletion(ctx, buyer.BuyerID))
	current := profile(t, fixture, 2)
	resolved, err := fixture.module.ResolvePrincipals(ctx, []int64{buyer.BuyerID, current.BuyerID, 999999})
	must(t, err)
	if len(resolved) != 1 || resolved[current.BuyerID] != 2 {
		t.Fatalf("closed or missing principal resolved: %v", resolved)
	}
}

func TestDefaultEntitlementQuota(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	buyer := profile(t, fixture, 1)
	entitlement, err := fixture.module.Entitlement(ctx, buyer.BuyerID)
	must(t, err)
	if entitlement.PlanCode != "free" || entitlement.MonthlyAnswerLimit != 100 {
		t.Fatal(entitlement)
	}
}

func TestOnlyReleasedBuyersAreSwept(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	released := profile(t, fixture, 1)
	closed := profile(t, fixture, 2)
	pending := profile(t, fixture, 3)
	must(t, fixture.module.CloseForDeletion(ctx, released.BuyerID))
	must(t, fixture.module.CloseForDeletion(ctx, closed.BuyerID))
	must(t, fixture.module.BeginDeletion(ctx, pending.BuyerID))
	release(t, fixture, released)
	fixture.now = fixture.now.AddDate(1, 0, 0)
	must(t, fixture.module.CleanupPII(ctx))
	if count(t, fixture, "SELECT count(*) FROM buyer.buyers WHERE buyer_id=$1 AND pii_cleared_at IS NOT NULL", released.BuyerID) != 1 {
		t.Fatal("released buyer not swept")
	}
	for _, buyerID := range []int64{closed.BuyerID, pending.BuyerID} {
		if count(t, fixture, "SELECT count(*) FROM buyer.buyers WHERE buyer_id=$1 AND pii_cleared_at IS NULL AND display_name='測試買家'", buyerID) != 1 {
			t.Fatal("closed but unreleased or pending PII cleared", buyerID)
		}
	}
}

func TestCloseForDeletionEffects(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	buyer := profile(t, fixture, 1)
	must(t, fixture.module.SubscribeRestock(ctx, buyer.BuyerID, pid(10), skuOf(10)))
	var deleted []BuyerDeleted
	events.Subscribe(fixture.bus, func(_ context.Context, event BuyerDeleted) error {
		deleted = append(deleted, event)
		return nil
	})
	for range 2 {
		must(t, fixture.module.CloseForDeletion(ctx, buyer.BuyerID))
	}
	if len(deleted) != 1 || deleted[0].BuyerID != buyer.BuyerID || !deleted[0].OccurredAt.Equal(fixture.now) {
		t.Fatal(deleted)
	}
	subscriptions := func() int64 {
		return count(t, fixture, "SELECT count(*) FROM buyer.restock_subscriptions WHERE buyer_id=$1", buyer.BuyerID)
	}
	if subscriptions() != 1 {
		t.Fatal("closing must keep the subscription until the account is erasable")
	}
	targeted := 0
	events.Subscribe(fixture.bus, func(context.Context, RestockTargeted) error {
		targeted++
		return nil
	})
	_, _, err := fixture.module.FanOut(ctx, FanOutInput{ProductID: pid(10), SKUID: skuOf(10), Limit: 10, OccurredAt: fixture.now})
	must(t, err)
	listed, err := fixture.module.ListRestock(ctx, RestockListInput{BuyerID: buyer.BuyerID})
	must(t, err)
	if targeted != 0 || len(listed.Items) != 0 || subscriptions() != 1 {
		t.Fatalf("a closed buyer must not be notified or listed: targeted=%d listed=%v", targeted, listed)
	}
	must(t, fixture.module.EraseBuyer(ctx, buyer.BuyerID))
	if subscriptions() != 1 {
		t.Fatal("a deactivated buyer who is not yet erasable keeps the subscription")
	}
	release(t, fixture, buyer)
	hold := holdAccount(t, fixture, buyer.AccountID)
	must(t, fixture.module.EraseBuyer(ctx, buyer.BuyerID))
	if subscriptions() != 1 {
		t.Fatal("a hold placed after the release keeps the subscription")
	}
	hold()
	must(t, fixture.module.EraseBuyer(ctx, buyer.BuyerID))
	if subscriptions() != 0 {
		t.Fatal("erasing a released buyer removes the subscription")
	}
}

func TestEventsUseInjectedOccurrenceTime(t *testing.T) {
	t.Parallel()
	fixture := setup(t)
	ctx := context.Background()
	buyer := profile(t, fixture, 1)
	timestamps := make(map[string]time.Time)
	events.Subscribe(fixture.bus, func(_ context.Context, event FavoriteAdded) error {
		timestamps["favorite.added"] = event.OccurredAt
		return nil
	})
	events.Subscribe(fixture.bus, func(_ context.Context, event FavoriteRemoved) error {
		timestamps["favorite.removed"] = event.OccurredAt
		return nil
	})
	events.Subscribe(fixture.bus, func(_ context.Context, event SellerFollowed) error {
		timestamps["seller.followed"] = event.OccurredAt
		return nil
	})
	events.Subscribe(fixture.bus, func(_ context.Context, event ProductViewed) error {
		timestamps["product.viewed"] = event.OccurredAt
		return nil
	})
	events.Subscribe(fixture.bus, func(_ context.Context, event RestockTargeted) error {
		timestamps["restock.targeted"] = event.OccurredAt
		return nil
	})
	events.Subscribe(fixture.bus, func(_ context.Context, event BuyerDeleted) error {
		timestamps["buyer.deleted"] = event.OccurredAt
		return nil
	})
	must(t, fixture.module.AddFavorite(ctx, buyer.BuyerID, pid(10)))
	must(t, fixture.module.Follow(ctx, buyer.BuyerID, 20))
	must(t, fixture.module.RecordVisit(ctx, buyer.BuyerID, pid(10)))
	must(t, fixture.module.SubscribeRestock(ctx, buyer.BuyerID, pid(10), skuOf(10)))
	{
		_, _, err := fixture.module.FanOut(ctx, FanOutInput{ProductID: pid(10), SKUID: skuOf(10), Limit: 100, OccurredAt: fixture.now})
		must(t, err)
	}
	must(t, fixture.module.CloseForDeletion(ctx, buyer.BuyerID))
	for _, name := range []string{"favorite.added", "favorite.removed", "seller.followed", "product.viewed", "restock.targeted", "buyer.deleted"} {
		if !timestamps[name].Equal(fixture.now) {
			t.Errorf("%s occurred at %s, want %s", name, timestamps[name], fixture.now)
		}
	}
}

func holdAccount(t *testing.T, fixture *fixture, accountID int64) (lift func()) {
	t.Helper()
	ctx := context.Background()
	registry := preservation.New(fixture.database, time.Now)
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	must(t, fixture.database.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Account(accountID), holder, preservation.Indefinite())
	}))
	return func() {
		t.Helper()
		must(t, fixture.database.InTx(ctx, func(ctx context.Context) error {
			return registry.Release(ctx, preservation.OwnerIdentity, holder)
		}))
	}
}
