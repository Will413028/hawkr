//go:build integration

package seller_test

import (
	"context"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) freezeReport(storeID ids.StoreID, reporter ids.AccountID, caseID ids.CaseID) (EvidenceSnapshot, error) {
	var snapshot EvidenceSnapshot
	err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		target, err := f.module.LockReportEvidenceTarget(ctx, EvidenceFreezeInput{StoreID: storeID, AccountID: reporter, CapturedAt: f.now})
		if err != nil {
			return err
		}
		snapshot, err = f.module.FreezeReportEvidence(ctx, target, caseID)
		return err
	})
	return snapshot, err
}

func (f *fixture) describedStore(t *testing.T) (ids.AccountID, Store) {
	t.Helper()
	accountID, s := f.exposable(t)
	coverToken, _ := f.stagePublic(t, media.Uploader{AccountID: accountID})
	cur := f.storeRow(t, s.StoreID)
	s, err := f.module.UpdateProfile(context.Background(), UpdateProfileInput{
		StoreID: s.StoreID, ExpectedVersion: cur.Version, Description: ptr("自家種的蔬果"), ContactPhone: ptr("0229010572"),
		Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"光復路一段 1 號"}}, Prize: ptr("優良農民"), WebsiteURL: ptr("https://farm.example.invalid"),
		CoverToken: coverToken, UploaderID: accountID,
	}, nil)
	must(t, err)
	return accountID, s
}

func (f *fixture) snapshotCount(t *testing.T, storeID ids.StoreID) int64 {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM seller.evidence_snapshots WHERE store_id = $1", storeID)
}

func (f *fixture) copyCount(t *testing.T) int64 {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM media.assets WHERE visibility = 'SECURE'")
}

func wantNotFound(t *testing.T, err error) {
	t.Helper()
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("err = %v，要 NotFound", err)
	}
}

func TestStoreReportEvidenceKeepsOnlyThePublicProfile(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.describedStore(t)
	assets := f.storeAssets(t, s.StoreID)
	reporter := f.account(t)
	caseID := ids.New[ids.CaseID](uuid.NewV7)

	snapshot, err := f.freezeReport(s.StoreID, reporter, caseID)
	must(t, err)

	var raw string
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT content::text FROM seller.evidence_snapshots WHERE id = $1", snapshot.ID).Scan(&raw))
	for _, private := range []string{"0229010572", "0912345678", "owner@example.com", "王小明", "光復路", "phone", "contact", "email"} {
		if strings.Contains(raw, private) {
			t.Errorf("快照含非公開資料 %q：%s", private, raw)
		}
	}
	c := snapshot.Content
	if c.StoreName != s.StoreName || c.Description != "自家種的蔬果" || c.Prize != "優良農民" || c.WebsiteURL != "https://farm.example.invalid" ||
		c.RegionCode != "TW" || c.AdministrativeArea != "63000" || c.Locality != "63000050" {
		t.Fatalf("快照內容 = %+v", c)
	}
	for name, pair := range map[string]struct {
		image    *EvidenceImage
		original *ids.AssetID
	}{"logo": {c.Logo, assets.logo}, "cover": {c.Cover, assets.cover}} {
		if pair.image == nil || pair.original == nil || pair.image.OriginalAssetID != *pair.original || pair.image.SecureAssetID == *pair.original {
			t.Fatalf("%s 快照圖片 = %+v，原圖 %v", name, pair.image, pair.original)
		}
	}
	if n := f.count(t, "SELECT count(*) FROM preservation.holds WHERE owner_module = 'seller' AND subject_kind = 'EVIDENCE_SNAPSHOT' AND subject_id = $1 AND holder_kind = 'REPORT_CASE' AND holder_id = $2", snapshot.ID.String(), caseID); n != 1 {
		t.Fatalf("保存登記 %d 筆", n)
	}
	read, err := f.module.EvidenceSnapshotsByIDs(context.Background(), []uuid.UUID{snapshot.ID})
	must(t, err)
	if len(read) != 1 || read[0].ID != snapshot.ID || read[0].StoreID != s.StoreID || read[0].Content.Description != c.Description || !read[0].CapturedAt.Equal(f.now) {
		t.Fatalf("讀回 = %+v", read)
	}
}

func TestStoreReportEvidenceIsSavedOncePerContent(t *testing.T) {
	t.Parallel()
	f := setup(t)
	accountID, s := f.describedStore(t)
	reporter := f.account(t)
	caseID := ids.New[ids.CaseID](uuid.NewV7)
	first, err := f.freezeReport(s.StoreID, reporter, caseID)
	must(t, err)
	copies := f.copyCount(t)

	again, err := f.freezeReport(s.StoreID, reporter, caseID)
	must(t, err)
	if again.ID != first.ID || f.snapshotCount(t, s.StoreID) != 1 || f.copyCount(t) != copies {
		t.Fatalf("內容沒變又保存一次：%s %s，列數 %d，副本 %d→%d", first.ID, again.ID, f.snapshotCount(t, s.StoreID), copies, f.copyCount(t))
	}

	f.logoed(t, accountID, s)
	changed, err := f.freezeReport(s.StoreID, reporter, caseID)
	must(t, err)
	if changed.ID == first.ID || f.snapshotCount(t, s.StoreID) != 2 {
		t.Fatalf("換了 logo 沒有新快照：列數 %d", f.snapshotCount(t, s.StoreID))
	}
}

func TestStoreReportEvidenceNeedsAStoreThatWasPublic(t *testing.T) {
	t.Parallel()
	f := setup(t)
	reporter := f.account(t)

	_, hidden := f.open(t)
	_, err := f.freezeReport(hidden.StoreID, reporter, ids.New[ids.CaseID](uuid.NewV7))
	wantNotFound(t, err)
	_, err = f.freezeReport(ids.New[ids.StoreID](uuid.NewV7), reporter, ids.New[ids.CaseID](uuid.NewV7))
	wantNotFound(t, err)

	accountID, s := f.exposable(t)
	_, err = f.db.Conn(context.Background()).Exec(context.Background(), "UPDATE seller.stores SET first_exposed_at = NULL WHERE store_id = $1", s.StoreID)
	must(t, err)
	if _, err := f.freezeReport(s.StoreID, reporter, ids.New[ids.CaseID](uuid.NewV7)); err != nil {
		t.Fatalf("公開中但還沒記下公開時間的店家：%v", err)
	}
	f.stampFirstExposed(t)
	_, err = sellerfixture.Close(context.Background(), f.db, f.module, accountID)
	must(t, err)
	if _, err := f.freezeReport(s.StoreID, reporter, ids.New[ids.CaseID](uuid.NewV7)); err != nil {
		t.Fatalf("剛關閉的公開店家：%v", err)
	}

	f.now = f.now.Add(retention.Period(retention.StoreClosure) + time.Second)
	_, err = f.module.PurgePII(context.Background())
	must(t, err)
	if !f.purged(t, s.StoreID) {
		t.Fatal("測試前提：店家要已清除")
	}
	_, err = f.freezeReport(s.StoreID, reporter, ids.New[ids.CaseID](uuid.NewV7))
	wantNotFound(t, err)
}

func TestStoreReportEvidenceCleanupKeepsHeldSnapshots(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.describedStore(t)
	snapshot, err := f.freezeReport(s.StoreID, f.account(t), ids.New[ids.CaseID](uuid.NewV7))
	must(t, err)

	n, err := f.module.CleanupEvidence(context.Background())
	must(t, err)
	if n != 0 || f.snapshotCount(t, s.StoreID) != 1 {
		t.Fatalf("保存中的快照被清掉：%d，剩 %d", n, f.snapshotCount(t, s.StoreID))
	}
	f.wantAsset(t, snapshot.Content.Logo.SecureAssetID, "ACTIVE")

	_, err = f.db.Conn(context.Background()).Exec(context.Background(), "DELETE FROM preservation.holds WHERE owner_module = 'seller' AND subject_id = $1", snapshot.ID.String())
	must(t, err)
	n, err = f.module.CleanupEvidence(context.Background())
	must(t, err)
	if n != 1 || f.snapshotCount(t, s.StoreID) != 0 {
		t.Fatalf("沒有保存登記的快照沒清：%d，剩 %d", n, f.snapshotCount(t, s.StoreID))
	}
	f.wantAsset(t, snapshot.Content.Logo.SecureAssetID, "DELETING")
	f.wantAsset(t, snapshot.Content.Cover.SecureAssetID, "DELETING")
}
