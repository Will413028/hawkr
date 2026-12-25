package payment

import "testing"

func TestUnbuiltDependenciesStayNil(t *testing.T) {
	t.Parallel()
	for name, d := range map[string]Deps{"nil": {}, "零值供應商": {Provider: &Provider{}, Charge: &ChargeProvider{}}} {
		p := portsOf(d)
		if p.Provider != nil {
			t.Errorf("%s：收款開通供應商 = %#v，預期 nil", name, p.Provider)
		}
		if p.Charge != nil {
			t.Errorf("%s：付款供應商 = %#v，預期 nil", name, p.Charge)
		}
		if p.Jobs != nil {
			t.Errorf("%s：Jobs = %#v，預期 nil", name, p.Jobs)
		}
		if p.Identity != nil {
			t.Errorf("%s：Identity = %#v，預期 nil", name, p.Identity)
		}
	}
}
