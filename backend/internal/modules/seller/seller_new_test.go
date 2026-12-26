package seller

import "testing"

func TestUnconfiguredSuppliersStayNil(t *testing.T) {
	t.Parallel()
	for name, d := range map[string]Deps{"nil": {}, "零值供應商": {Registry: &Registry{}}} {
		p := portsOf(d)
		if p.Registry != nil {
			t.Errorf("%s：商工登記 = %#v，預期 nil", name, p.Registry)
		}
	}
	if NewRegistry(nil) != nil {
		t.Error("沒有 client 不得得到商工登記供應商")
	}
}
