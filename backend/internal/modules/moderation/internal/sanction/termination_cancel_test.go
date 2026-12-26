package sanction

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

func TestCancelsUnshippedOrdersByDefaultDependsOnTheGround(t *testing.T) {
	t.Parallel()
	for ground, want := range map[seller.TerminationGround]bool{
		seller.GroundFraud: true, seller.GroundFoodSafetyIncident: true, seller.GroundPlatformSecurity: true, seller.GroundLicenseRevoked: true,
		seller.GroundNotice: false, seller.GroundMaterialBreach: false, seller.GroundCeasedBusiness: false, seller.GroundDissolution: false,
		seller.GroundBankruptcy: false, seller.GroundOtherSerious: false,
	} {
		if got := (TerminationBasis{Ground: ground}).CancelsUnshippedOrders(false); got != want {
			t.Errorf("%s 預設取消未出貨 = %v，預期 %v", ground, got, want)
		}
	}
}

func TestLinkedAccountFollowsTheSourceMeasure(t *testing.T) {
	t.Parallel()
	for _, source := range []bool{true, false} {
		if got := (TerminationBasis{Ground: seller.GroundLinkedAccount}).CancelsUnshippedOrders(source); got != source {
			t.Errorf("關聯終止（來源 %v）= %v", source, got)
		}
	}
}

func TestAnExplicitCancelChoiceWinsOverTheDefault(t *testing.T) {
	t.Parallel()
	yes, no := true, false
	if (TerminationBasis{Ground: seller.GroundFraud, CancelUnshippedOrders: &no}).CancelsUnshippedOrders(true) {
		t.Error("明確的否應蓋過預設")
	}
	if !(TerminationBasis{Ground: seller.GroundBankruptcy, CancelUnshippedOrders: &yes}).CancelsUnshippedOrders(false) {
		t.Error("明確的是應蓋過預設")
	}
}
