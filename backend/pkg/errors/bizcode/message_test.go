package bizcode

import "testing"

func TestMessage_CoversRepresentativeCodes(t *testing.T) {
	for _, code := range []int32{
		InsufficientStock,
		CheckoutLockFailed,
		DelegationResourceVersionConflict,
		DelegationUpstreamUnavailable,
		DelegationCapabilityDependencyIncomplete,
	} {
		if Message(code) == "" {
			t.Errorf("Message(%d) 為空，錯誤碼.md 有登記訊息", code)
		}
	}
}

func TestMessage_UnknownCodeReturnsEmpty(t *testing.T) {
	for _, code := range []int32{0, 999999, -1} {
		if got := Message(code); got != "" {
			t.Errorf("Message(%d) = %q，預期空字串", code, got)
		}
	}
}
