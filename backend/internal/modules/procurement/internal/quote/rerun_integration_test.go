//go:build integration

package quote_test

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestDeleteShortlistEchoesTheRequestedVersionWhenTheRerunFindsNoEntry(t *testing.T) {
	f := newFixture(t)
	r := f.respond(f.publication, idfixture.Store(11), version{goods: 400}, version{goods: 450})
	_, err := f.service().PutShortlist(t.Context(), f.buyer, f.request, r, 1)
	must(t, err)
	testdb.BetweenAttempts(t, f.d, "procurement.buyer_shortlist_entries", "40001", func() {
		if _, err := f.d.Pool().Exec(t.Context(), "DELETE FROM procurement.buyer_shortlist_entries WHERE seller_response_id = $1", r); err != nil {
			t.Error(err)
		}
	})

	e, err := f.service().DeleteShortlist(t.Context(), f.buyer, f.request, r, 2)
	must(t, err)

	if e.Version != 2 || e.Present {
		t.Fatalf("重跑時沒有可移除的項目，要回呼叫方給的版本：%+v", e)
	}
}
