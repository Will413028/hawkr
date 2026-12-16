package middleware

import "testing"

func TestRedactQuery(t *testing.T) {
	const R = `"[REDACTED]"`
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"guest_id snake", "guest_id=abc-123", "guest_id=" + R},
		{"guestId camel", "guestId=abc-123", "guestId=" + R},
		{"guest-id dash", "guest-id=abc-123", "guest-id=" + R},
		{"GUEST_ID upper", "GUEST_ID=abc-123", "GUEST_ID=" + R},
		{"existing sensitive key also covered", "token=eyJhbG", "token=" + R},
		{"stagedToken camel", "stagedToken=eyJhbG", "stagedToken=" + R},
		{"staged_token snake", "staged_token=eyJhbG", "staged_token=" + R},
		{"KYC 前綴變體", "document_staged_tokens=d1", "document_staged_tokens=" + R},

		{"ordinary params untouched", "page=1&size=20", "page=1&size=20"},
		{"only the sensitive one is masked", "page=1&guest_id=x&size=20", "page=1&guest_id=" + R + "&size=20"},
		{"substring is not a match", "guest_identity=keep", "guest_identity=" + R},

		{"semicolon separator", "page=1;guest_id=x", "page=1;guest_id=" + R},
		{"bare flag has no value to hide", "debug&guest_id=x", "debug&guest_id=" + R},
		{"empty value", "guest_id=", "guest_id=" + R},
		{"trailing separator", "guest_id=x&", "guest_id=" + R + "&"},
		{"percent-encoded key still matched", "guest%5Fid=x", "guest%5Fid=" + R},
		{"empty query", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := redactQuery(c.in); got != c.want {
				t.Errorf("redactQuery(%q)\n got: %s\nwant: %s", c.in, got, c.want)
			}
		})
	}
}

func TestIsSensitiveKey_LookalikeNotSubstringMatched(t *testing.T) {
	if isSensitiveKey(normalizeKey("guest_identity")) {
		t.Fatalf(`isSensitiveKey must do exact-match, not substring/prefix match — "guest_identity" is not "guestid"`)
	}
}

func TestRedactBodyCoversGuestId(t *testing.T) {
	got := redactBody([]byte(`{"guestId":"abc-123","skuId":"361"}`))
	want := `{"guestId":"[REDACTED]","skuId":"361"}`
	if got != want {
		t.Errorf("redactBody\n got: %s\nwant: %s", got, want)
	}
}
