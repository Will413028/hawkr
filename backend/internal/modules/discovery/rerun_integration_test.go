//go:build integration

package discovery

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func TestRecomputeReportsNothingWrittenWhenTheRerunFindsANewerResult(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	x := newFixture(t)
	x.f.add(idfixture.Store(1), days(200))
	testdb.BetweenAttempts(t, x.d, "discovery.seller_scores", "40001", func() {
		if r, err := x.module.RecomputeSellerScores(ctx); err != nil || !r.Written {
			t.Errorf("另一次重算應寫入：%+v %v", r, err)
		}
	})

	r, err := x.module.RecomputeSellerScores(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if r.Written {
		t.Fatal("提交的那一次沒有寫入分數")
	}
}
