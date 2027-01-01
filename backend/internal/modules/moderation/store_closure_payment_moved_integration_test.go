//go:build integration

package moderation

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func TestAReopenRollsBackWhenPaymentCannotClearTheClosure(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	reopened := record[seller.StoreReopened](f)
	accountID, s, m := f.terminated(t, seller.GroundCeasedBusiness)
	sellerfixture.FailPaymentStoreState(t, f.db, "DELETE")
	current := f.measureOf(t, m.ID)
	if _, err := f.module.RevokeMeasure(context.Background(), RevokeMeasureInput{Action: "test", MeasureID: m.ID, AdminID: idfixture.Admin(9), ExpectedVersion: current.Version, Reason: RevokeAdminCorrection}); err == nil {
		t.Fatal("payment 清不掉關店紀錄時撤銷要失敗")
	}
	got := f.storeRow(t, s.StoreID)
	if got.Status != seller.Closed || f.isSeller(t, accountID) || len(reopened.all()) != 0 || f.measureOf(t, m.ID).State == StateRevoked || !sellerfixture.PaymentSeesClosed(t, f.db, s.StoreID) {
		t.Fatalf("整個撤銷要回滾：%+v reopened=%+v", got, reopened.all())
	}
}
