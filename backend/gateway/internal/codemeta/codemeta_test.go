package codemeta

import "testing"

func TestDelegationAuditActionFilterKnowsTheProductActionsAddedWithTheCatalogMigration(t *testing.T) {
	for _, a := range []string{"PRODUCT_DELETE", "PRODUCT_STOCK_ADJUST", "PRODUCT_STOCK_SET", "PRODUCT_DRAFT", "PRODUCT_UPDATE", "MEDIA_UPLOAD"} {
		if !IsKnownDelegationAuditAction(a) {
			t.Errorf("%s 不在稽核動作篩選集", a)
		}
	}
	if IsKnownDelegationAuditAction("PRODUCT_NO_SUCH") {
		t.Error("不認得的動作不能通過")
	}
}
