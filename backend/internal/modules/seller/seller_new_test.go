package seller

import "testing"

func TestUnbuiltDependenciesStayNil(t *testing.T) {
	t.Parallel()
	for name, d := range map[string]Deps{"nil": {}, "零值供應商": {Registry: &Registry{}}} {
		p := portsOf(d)
		if p.Registry != nil {
			t.Errorf("%s：商工登記 = %#v，預期 nil", name, p.Registry)
		}
		if p.Jobs != nil {
			t.Errorf("%s：Jobs = %#v，預期 nil", name, p.Jobs)
		}
		if p.Media != nil {
			t.Errorf("%s：Media = %#v，預期 nil", name, p.Media)
		}
		if p.Calendar != nil {
			t.Errorf("%s：Calendar = %#v，預期 nil", name, p.Calendar)
		}
		if p.ContentMatch != nil {
			t.Errorf("%s：ContentMatch = %#v，預期 nil", name, p.ContentMatch)
		}
	}
	if NewRegistry(nil) != nil {
		t.Error("沒有 client 不得得到商工登記供應商")
	}
}
