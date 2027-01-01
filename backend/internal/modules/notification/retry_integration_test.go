//go:build integration

package notification

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/deliver"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/reach"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestResendDoesNotKeepHasMoreFromTheFailedAttempt(t *testing.T) {
	f := setupIntake(t)
	svc := f.reachService()
	intent := f.seedIntent(t, "buyer_measure_issued", reachClock.Add(-6*time.Hour))
	for account := range int64(3) {
		f.seedDelivery(t, intent, idfixture.Account(account+1), "EMAIL", "FAILED_PERMANENT", deliver.ReasonEmailRejected, reachClock.Add(-3*time.Hour))
	}
	testdb.BetweenAttempts(t, f.db, "adminaudit.records", "40001", func() {
		f.mustExec(t, `UPDATE notification.deliveries SET status = 'SENT', failure_reason = NULL, sent_at = updated_at WHERE account_id > '00000000-0000-7000-800a-000000000001'`)
	})

	res, err := svc.Resend(context.Background(), f.resendWindow(reach.ResendInput{MaxCount: 2}))

	if err != nil || res.Count != 1 || res.HasMore {
		t.Fatalf("Resend = %+v, %v", res, err)
	}
	if n := f.count(t, `SELECT count(*) FROM adminaudit.records WHERE detail->>'has_more' = 'false'`); n != 1 {
		t.Fatalf("audit rows with has_more=false = %d, want 1", n)
	}
}
