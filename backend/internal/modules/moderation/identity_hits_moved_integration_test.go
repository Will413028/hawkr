//go:build integration

package moderation

import (
	"context"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestFingerprintSyncedByTheSanctionedAccountAfterTheSanctionIsAHit(t *testing.T) {
	t.Parallel()
	for name, oFirst := range map[string]bool{"O 的 hash 較早": true, "O 的 hash 較晚": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setupSanctions(t)
			_, sS := f.approvedWithFingerprints(t, fpOther)
			var accountO ids.AccountID
			var sO seller.Store
			if oFirst {
				f.tick(time.Hour)
				accountO, sO = f.approvedWithFingerprints(t, fpShared)
			}
			f.tick(time.Hour)
			m := f.terminate(t, sS.StoreID, seller.GroundFraud)
			f.tick(time.Hour)
			if got := f.hitAccounts(t, m.ID, m.AccountID, f.now); len(got) != 0 {
				t.Fatalf("新 fingerprint 同步之前沒有命中：%v", got)
			}
			snap := enabledSnapshot
			snap.BankFingerprints = []string{fpOther, fpShared}
			f.setPayment(t, sS.StoreID, snap)
			newAt := f.firstFingerprintAfter(t, sS.StoreID, m.CreatedAt)
			f.tick(time.Hour)
			if !oFirst {
				accountO, sO = f.approvedWithFingerprints(t, fpShared)
				f.tick(time.Hour)
			}
			want := newAt
			if !oFirst {
				want = f.firstFingerprintAt(t, sO.StoreID)
			}
			linked := f.measureOf(t, m.ID).LinkedAccounts
			if len(linked) != 1 || linked[0].AccountID != accountO || linked[0].Matched != seller.LinkedBankAccount || linked[0].CanCreateLinkedTermination {
				t.Fatalf("關聯帳號要列出 O（銀行帳號、只列出）：%+v", linked)
			}
			items := f.sharedBankItems(t)
			if len(items) != 1 {
				t.Fatalf("待辦恰一筆：%+v", items)
			}
			got := items[0]
			if got.ItemID != m.ID.String()+"/"+accountO.String() || got.Start == nil || !got.Start.Equal(want) || got.Due == nil || !got.Due.Equal(want.Add(168*time.Hour)) {
				t.Fatalf("待辦列：%+v 預期開始 %s", got, want)
			}
		})
	}
}

func TestTaxIDGainedByTheSanctionedAccountAfterTheSanctionListsAndBlocksTheSameAccounts(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountS, storeS := f.open(t)
	f.savedDraft(t, companyDraft(accountS, taxIDOne))
	accountO, storeO, subO := f.submittedCompany(t, taxIDTwo)
	accountR, _ := f.open(t)
	f.savedDraft(t, companyDraft(accountR, taxIDTwo))
	f.tick(time.Hour)
	m := f.suspend(t, storeS.StoreID)
	f.tick(time.Hour)
	if got := f.hitAccounts(t, m.ID, m.AccountID, f.now); len(got) != 0 {
		t.Fatalf("前提：S 只有統編一，沒有命中：%v", got)
	}
	f.copyTaxHashes(t, storeO.StoreID, storeS.StoreID)
	f.tick(time.Hour)
	listed := f.linkedAccountIDs(t, m.ID)
	wantSet := []ids.AccountID{accountO, accountR}
	slices.SortFunc(wantSet, ids.AccountID.Compare)
	if !slices.Equal(listed, wantSet) {
		t.Fatalf("關聯帳號 %v，預期 O 與 R %v", listed, wantSet)
	}
	for _, l := range f.measureOf(t, m.ID).LinkedAccounts {
		if l.Matched != seller.LinkedUBN {
			t.Fatalf("統編命中要標成統編：%+v", l)
		}
	}
	if err := approve(f, subO); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("O 核准要被擋：%v", err)
	}
	if got, err := f.seller.AdminKYCApplication(ctx, subO.ID); err != nil || got.Status != seller.KYCStatusSubmitted {
		t.Fatalf("O 的申請仍是已送出：%v %v", got.Status, err)
	}
	if !f.identityBlocked(t, taxIDTwo) {
		t.Fatal("新增的統編 hash 要擋下別的帳號送出")
	}
	f.revoke(t, m)
	if f.identityBlocked(t, taxIDTwo) {
		t.Fatal("處分撤銷之後不再擋")
	}
}

func TestCurrentHashesStopHittingWhenTheSanctionIsRevoked(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	m, accountO, accountR := f.gainedIdentities(t, func(storeID uuid.UUID) Measure { return f.suspend(t, storeID) })
	want := []ids.AccountID{accountO, accountR}
	slices.SortFunc(want, ids.AccountID.Compare)
	if got := f.hitAccounts(t, m.ID, m.AccountID, f.now); !slices.Equal(got, want) {
		t.Fatalf("前提：撤銷前命中 O 與 R：%v", got)
	}
	if items := f.sharedBankItems(t); len(items) != 1 {
		t.Fatalf("前提：撤銷前待辦一筆：%+v", items)
	}
	f.revoke(t, m)
	if got := f.hitAccounts(t, m.ID, m.AccountID, f.now); len(got) != 0 {
		t.Fatalf("撤銷之後不命中：%v", got)
	}
	if items := f.sharedBankItems(t); len(items) != 0 {
		t.Fatalf("撤銷之後待辦消失：%+v", items)
	}
	if f.identityBlocked(t, taxIDTwo) {
		t.Fatal("撤銷之後不擋")
	}
}

func TestHitsStopAtExpiryWithoutWaitingForTheSnapshotCleanup(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	endsAt := f.now.Add(72 * time.Hour)
	m, accountO, accountR := f.gainedIdentities(t, func(storeID uuid.UUID) Measure {
		return f.violate(t, storeID, SeverityHigh, MeasureSuspension, &endsAt)
	})
	want := []ids.AccountID{accountO, accountR}
	slices.SortFunc(want, ids.AccountID.Compare)
	if got := f.hitAccounts(t, m.ID, m.AccountID, f.now); !slices.Equal(got, want) {
		t.Fatalf("前提：到期前命中 O 與 R：%v", got)
	}
	f.now = endsAt.Add(time.Minute)
	if n := f.countRows(t, "SELECT count(*) FROM seller.measure_identities mi JOIN seller.restrictions r ON r.id = mi.restriction_id WHERE r.source_id = $1::uuid::text", m.ID); n == 0 {
		t.Fatal("前提：job 還沒跑，快照還在")
	}
	if got := f.hitAccounts(t, m.ID, m.AccountID, f.now); len(got) != 0 {
		t.Fatalf("到期之後不命中：%v", got)
	}
	if items := f.sharedBankItems(t); len(items) != 0 {
		t.Fatalf("到期之後待辦消失：%+v", items)
	}
	if f.identityBlocked(t, taxIDTwo) {
		t.Fatal("到期之後不擋")
	}
}

func TestEffectiveNoticeTerminationCarriesNoIdentityEffect(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, storeS, subS := f.submittedCompany(t, taxIDOne)
	must(t, approve(f, subS))
	snap := enabledSnapshot
	snap.BankFingerprints = []string{fpShared}
	f.setPayment(t, storeS.StoreID, snap)
	notice := f.terminate(t, storeS.StoreID, seller.GroundNotice)
	f.now = f.now.Add(721 * time.Hour)
	f.enterClosing(t, notice)
	if !f.effectiveAt(t, notice.AccountID, f.now) {
		t.Fatal("前提：預告終止已生效")
	}
	if n := f.countRows(t, "SELECT count(*) FROM seller.measure_identities mi JOIN seller.restrictions r ON r.id = mi.restriction_id WHERE r.source_id = $1::uuid::text", notice.ID); n != 0 {
		t.Fatalf("預告終止沒有快照：%d", n)
	}
	accountR, storeR := f.open(t)
	f.savedDraft(t, companyDraft(accountR, taxIDTwo))
	f.tick(time.Hour)
	snap.BankFingerprints = []string{fpShared, fpOther}
	f.setPayment(t, storeS.StoreID, snap)
	f.copyTaxHashes(t, storeR.StoreID, storeS.StoreID)
	f.tick(time.Hour)
	f.approvedWithFingerprints(t, fpShared, fpOther)
	if got := f.hitAccounts(t, notice.ID, notice.AccountID, f.now); len(got) != 0 {
		t.Fatalf("預告終止不命中：%v", got)
	}
	if got := f.linkedAccountIDs(t, notice.ID); len(got) != 0 {
		t.Fatalf("關聯帳號為空：%v", got)
	}
	if items := f.sharedBankItems(t); len(items) != 0 {
		t.Fatalf("沒有待辦：%+v", items)
	}
	if f.identityBlocked(t, taxIDOne) || f.identityBlocked(t, taxIDTwo) {
		t.Fatal("預告終止不擋別的帳號送出（舊的與新的統編）")
	}
}
