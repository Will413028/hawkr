package payment

import "github.com/Will413028/hawkr/backend/internal/modules/preservation"

import "testing"

func TestUnconfiguredSuppliersStayNil(t *testing.T) {
	t.Parallel()
	for name, d := range map[string]Deps{"nil": {Preservation: &preservation.Module{}}, "零值供應商": {Provider: &Provider{}, Charge: &ChargeProvider{}}} {
		p := portsOf(d)
		if p.Provider != nil {
			t.Errorf("%s：收款開通供應商 = %#v，預期 nil", name, p.Provider)
		}
		if p.Charge != nil {
			t.Errorf("%s：付款供應商 = %#v，預期 nil", name, p.Charge)
		}
	}
}
