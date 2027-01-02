package model

import (
	"testing"
	"uuid"
)

func TestBannerActionGivesAProductOnlyForAProductTarget(t *testing.T) {
	t.Parallel()
	target := uuid.NewV7().String()
	if id, ok := (BannerAction{Type: BannerActionProduct, Target: target}).Product(); !ok || id.String() != target {
		t.Errorf("product action: id = %s ok = %t", id, ok)
	}
	for name, action := range map[string]BannerAction{
		"post":      {Type: BannerActionPost, Target: target},
		"bad value": {Type: BannerActionProduct, Target: "x"},
	} {
		if id, ok := action.Product(); ok || !id.IsZero() {
			t.Errorf("%s: id = %s ok = %t, want refusal", name, id, ok)
		}
	}
}
