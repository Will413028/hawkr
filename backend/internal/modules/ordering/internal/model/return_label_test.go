package model

import (
	"testing"
	"uuid"
)

func TestReturnReasonsDecideWhoPaysTheReturnShipping(t *testing.T) {
	t.Parallel()
	for reason, seller := range map[ReturnReasonCode]bool{
		ReturnReasonDefective: true, ReturnReasonWrongItem: true, ReturnReasonNotAsDescribed: true,
		ReturnReasonChangeOfMind: false, ReturnReasonOther: false,
	} {
		if reason.SellerPaysShipping() != seller || reason.Rejectable() == seller {
			t.Errorf("%s: seller pays = %t, rejectable = %t", reason, reason.SellerPaysShipping(), reason.Rejectable())
		}
	}
	if unknown := ReturnReasonCode("UNKNOWN"); unknown.SellerPaysShipping() || unknown.Rejectable() {
		t.Error("an unknown reason must be neither")
	}
}

func TestReturnLabelIsKeptApartFromThePhotos(t *testing.T) {
	t.Parallel()
	var r ReturnRequest
	claim := AfterSaleEvidence{ID: uuid.NewV7(), Role: EvidenceBuyerClaim}
	label := AfterSaleEvidence{ID: uuid.NewV7(), Role: EvidenceReturnLabel}
	inspection := AfterSaleEvidence{ID: uuid.NewV7(), Role: EvidenceSellerInspection}
	for _, e := range []AfterSaleEvidence{claim, label, inspection} {
		r.AddEvidence(e)
	}
	if len(r.Evidence) != 2 || r.Evidence[0] != claim || r.Evidence[1] != inspection || r.Label == nil || *r.Label != label {
		t.Fatalf("evidence = %+v, label = %+v", r.Evidence, r.Label)
	}
}
