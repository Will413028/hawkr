package identity

import "testing"

func TestUnbuiltAdminVerifierIsNotWired(t *testing.T) {
	t.Parallel()
	for name, v := range map[string]*AdminVerifier{"nil": nil, "零值": {}} {
		if got := adminOf(v); got != nil {
			t.Errorf("%s：adminOf = %#v，預期 nil", name, got)
		}
	}
}
