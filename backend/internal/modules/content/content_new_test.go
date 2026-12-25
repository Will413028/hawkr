package content

import "testing"

func TestUnbuiltDependenciesStayNil(t *testing.T) {
	t.Parallel()
	p := portsOf(Deps{})
	if p.Social != nil {
		t.Errorf("Social = %#v，預期 nil", p.Social)
	}
	if p.Products != nil {
		t.Errorf("Products = %#v，預期 nil", p.Products)
	}
	if p.Media != nil {
		t.Errorf("Media = %#v，預期 nil", p.Media)
	}
}
