package account

import "testing"

func TestAccountQueryTakesOnlyAnAccountID(t *testing.T) {
	if id, ok := accountIDQuery("42"); !ok || id != 42 {
		t.Fatalf("accountIDQuery(42) = %d, %v", id, ok)
	}
	for _, q := range []string{"will", "will@example.com", "@example.com", "42abc", "0", "-42", "99999999999999999999"} {
		if id, ok := accountIDQuery(q); ok {
			t.Errorf("accountIDQuery(%q) = %d, want no match", q, id)
		}
	}
}
