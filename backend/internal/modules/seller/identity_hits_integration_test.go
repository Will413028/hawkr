//go:build integration

package seller_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) hitAccounts(t *testing.T, measureID ids.MeasureID, exceptAccount ids.AccountID, at time.Time) []ids.AccountID {
	t.Helper()
	return sellerfixture.HitAccounts(t, f.db, measureID, exceptAccount, at)
}

func TestMeasureLinkedAccountIDsUsesCurrentIdentityHashes(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountS, _ := f.approvedWithFingerprints(t, fpShared)
	accountO, _ := f.approvedWithFingerprints(t, fpShared)
	measureID := uuid.NewV7()
	var got []ids.AccountID
	if err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		var err error
		got, err = f.module.MeasureLinkedAccountIDs(ctx, f.db.Conn(ctx), accountS)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []ids.AccountID{accountO}) {
		t.Fatalf("linked accounts = %v, want [%s]", got, accountO)
	}
	if count := f.count(t, "SELECT count(*) FROM seller.measure_identities mi JOIN seller.restrictions r ON r.id = mi.restriction_id WHERE r.source_id = $1::uuid::text", measureID); count != 0 {
		t.Fatalf("content takedown wrote measure_identities: %d", count)
	}
}

func TestSnapshotStillHitsAfterTheSanctionedAccountsHashesExpire(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountS, sS := f.approvedWithFingerprints(t, fpShared)
	accountO, _ := f.approvedWithFingerprints(t, fpShared)
	m := f.suspend(t, sS.StoreID)
	if got := f.linkedAccountIDs(t, m); !slices.Equal(got, []ids.AccountID{accountO}) {
		t.Fatalf("前提：處分時 O 已命中：%v", got)
	}
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountS)
	must(t, err)
	closedAt := f.now
	f.now = closedAt.Add(retention.Period(retention.StoreClosure) + time.Second)
	if _, err := f.module.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	f.now = closedAt.Add(retention.Period(retention.IdentityHash) + time.Hour)
	if _, err := f.module.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	if n := f.fingerprintRows(t, sS.StoreID); n != 0 {
		t.Fatalf("前提：S 的 hash 已過期刪除：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.measure_identities mi JOIN seller.restrictions r ON r.id = mi.restriction_id WHERE r.source_id = $1::uuid::text", m.ID); n == 0 {
		t.Fatal("前提：快照還在")
	}
	if got := f.hitAccounts(t, m.ID, m.AccountID, f.now); !slices.Equal(got, []ids.AccountID{accountO}) {
		t.Fatalf("快照仍命中 O：%v", got)
	}
	if got := f.linkedAccountIDs(t, m); !slices.Equal(got, []ids.AccountID{accountO}) {
		t.Fatalf("關聯帳號仍列出 O：%v", got)
	}
}
