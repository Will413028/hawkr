package buyer

import "testing"

func TestUnbuiltDependenciesStayNil(t *testing.T) {
	t.Parallel()
	p := portsOf(Deps{})
	if p.Media != nil {
		t.Errorf("Media = %#v，預期 nil", p.Media)
	}
	if p.Jobs != nil {
		t.Errorf("Jobs = %#v，預期 nil", p.Jobs)
	}
}
