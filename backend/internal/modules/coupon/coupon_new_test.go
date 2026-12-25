package coupon

import "testing"

func TestUnbuiltDependenciesStayNil(t *testing.T) {
	t.Parallel()
	p := portsOf(Deps{})
	if p.StoreFacts != nil {
		t.Errorf("StoreFacts = %#v，預期 nil", p.StoreFacts)
	}
	if p.Buyers != nil {
		t.Errorf("Buyers = %#v，預期 nil", p.Buyers)
	}
	if p.Jobs != nil {
		t.Errorf("Jobs = %#v，預期 nil", p.Jobs)
	}
}
