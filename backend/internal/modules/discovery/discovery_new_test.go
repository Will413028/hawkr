package discovery

import "testing"

func TestUnbuiltDependenciesStayNil(t *testing.T) {
	t.Parallel()
	p := portsOf(Deps{})
	if p.Orders != nil {
		t.Errorf("Orders = %#v，預期 nil", p.Orders)
	}
	if p.Products != nil {
		t.Errorf("Products = %#v，預期 nil", p.Products)
	}
	if p.Collections != nil {
		t.Errorf("Collections = %#v，預期 nil", p.Collections)
	}
	if p.Reviews != nil {
		t.Errorf("Reviews = %#v，預期 nil", p.Reviews)
	}
	if p.Stores != nil {
		t.Errorf("Stores = %#v，預期 nil", p.Stores)
	}
}
