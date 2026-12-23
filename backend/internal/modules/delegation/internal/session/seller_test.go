package session

import (
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
)

func TestSellerSessionRecordsExpireAtTheRetentionCutoff(t *testing.T) {
	now := time.Date(2029, 1, 1, 0, 0, 0, 0, time.UTC)
	cutoff := now.Add(-730 * 24 * time.Hour)
	for _, c := range []struct {
		issued time.Time
		want   bool
	}{{cutoff.Add(-time.Microsecond), true}, {cutoff, false}, {now, false}} {
		got := toSellerSession(store.DelegationDelegatedOperationSession{IssuedAt: c.issued, Status: string(model.DelegationActive)}, store.SessionActionCountsOfRow{}, now)
		if got.RecordsExpired != c.want {
			t.Fatalf("開始時間 %s：records expired = %v", c.issued, got.RecordsExpired)
		}
	}
}
