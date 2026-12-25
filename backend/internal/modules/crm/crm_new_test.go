package crm

import "testing"

func TestUnbuiltDependenciesStayNil(t *testing.T) {
	t.Parallel()
	p := portsOf(Deps{})
	if p.Jobs != nil {
		t.Errorf("Jobs = %#v，預期 nil", p.Jobs)
	}
	if p.Buyers != nil {
		t.Errorf("Buyers = %#v，預期 nil", p.Buyers)
	}
	if p.Stores != nil {
		t.Errorf("Stores = %#v，預期 nil", p.Stores)
	}
}
