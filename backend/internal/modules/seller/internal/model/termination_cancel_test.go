package model

import "testing"

func TestCancelsUnshippedOrdersByDefaultDependsOnTheGround(t *testing.T) {
	t.Parallel()
	for ground, want := range map[TerminationGround]bool{
		GroundFraud: true, GroundFoodSafetyIncident: true, GroundPlatformSecurity: true, GroundLicenseRevoked: true,
		GroundNotice: false, GroundMaterialBreach: false, GroundCeasedBusiness: false, GroundDissolution: false,
		GroundBankruptcy: false, GroundOtherSerious: false,
	} {
		if got := (TerminationBasis{Ground: ground}).CancelsUnshippedOrders(false); got != want {
			t.Errorf("%s 預設取消未出貨 = %v，預期 %v", ground, got, want)
		}
	}
}

func TestLinkedAccountFollowsTheSourceMeasure(t *testing.T) {
	t.Parallel()
	for _, source := range []bool{true, false} {
		if got := (TerminationBasis{Ground: GroundLinkedAccount}).CancelsUnshippedOrders(source); got != source {
			t.Errorf("關聯終止（來源 %v）= %v", source, got)
		}
	}
}

func TestAnExplicitCancelChoiceWinsOverTheDefault(t *testing.T) {
	t.Parallel()
	yes, no := true, false
	if (TerminationBasis{Ground: GroundFraud, CancelUnshippedOrders: &no}).CancelsUnshippedOrders(true) {
		t.Error("明確的否應蓋過預設")
	}
	if !(TerminationBasis{Ground: GroundBankruptcy, CancelUnshippedOrders: &yes}).CancelsUnshippedOrders(false) {
		t.Error("明確的是應蓋過預設")
	}
}
