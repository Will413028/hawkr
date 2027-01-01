package account

import (
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestAccountQueryTakesOnlyAnAccountID(t *testing.T) {
	want := idfixture.Account(42)
	if id, ok := accountIDQuery(want.String()); !ok || id != want {
		t.Fatalf("accountIDQuery(%s) = %s, %v", want, id, ok)
	}
	for _, q := range []string{"will", "will@example.com", "@example.com", "42", "42abc", "0", "-42", uuid.Nil().String(), "urn:uuid:" + want.String()} {
		if id, ok := accountIDQuery(q); ok {
			t.Errorf("accountIDQuery(%q) = %s, want no match", q, id)
		}
	}
}
