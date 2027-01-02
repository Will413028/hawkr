//go:build integration

package moderation

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestSharedProviderBankFingerprintIsListedButNeverTerminates(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	accountS, sS := f.approvedWithFingerprints(t, fpShared)
	accountO, sO := f.approvedWithFingerprints(t, fpShared)
	accountN, _ := f.approvedWithFingerprints(t, fpOther)
	source := f.terminate(t, sS.StoreID, seller.GroundFraud)
	byAccount := map[ids.AccountID]LinkedAccount{}
	for _, l := range f.measureOf(t, source.ID).LinkedAccounts {
		byAccount[l.AccountID] = l
	}
	if len(byAccount) != 1 {
		t.Fatalf("只有共用 fingerprint 的 O 命中（N 的 fingerprint 不同）：%+v", byAccount)
	}
	if o := byAccount[accountO]; o.Matched != seller.LinkedBankAccount || o.CanCreateLinkedTermination || o.TerminationEffect != nil || o.StoreID != sO.StoreID {
		t.Fatalf("fingerprint 命中只列出：%+v", o)
	}
	src := source.ID
	if _, err := f.createTermination(sO.StoreID, seller.GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &src }); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("只命中 fingerprint 不能建立關聯終止：%v", err)
	}
	for _, a := range []ids.AccountID{accountO, accountN} {
		if n := f.countRows(t, "SELECT count(*) FROM moderation.measures WHERE account_id = $1", a); n != 0 {
			t.Fatalf("命中不自動建立任何措施：帳號 %s 有 %d 筆", a, n)
		}
	}
	_ = accountS
}
