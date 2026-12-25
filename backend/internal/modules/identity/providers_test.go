package identity

import "testing"

func TestMissingJobsClientStaysANilQueue(t *testing.T) {
	t.Parallel()
	if got := queueOf(nil); got != nil {
		t.Errorf("queueOf(nil) = %#v，預期 nil：非 nil 的空指標會繞過帳號服務的缺依賴檢查", got)
	}
}

func TestUnbuiltAdminVerifierIsNotWired(t *testing.T) {
	t.Parallel()
	for name, v := range map[string]*AdminVerifier{"nil": nil, "零值": {}} {
		if got := adminOf(v); got != nil {
			t.Errorf("%s：adminOf = %#v，預期 nil", name, got)
		}
	}
}
