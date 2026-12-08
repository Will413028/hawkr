package account

import (
	"log/slog"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func TestCreateUnresolvedCoversTheCreateFailedAndThePurgeTerminalStatesPastTheRetention(t *testing.T) {
	now := time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC)
	old := now.Add(-IdempotencyRetention - time.Hour)
	recent := now.Add(-UnresolvedDeadline - time.Hour)
	reason := func(s string) *string { return &s }
	failed := &now
	for name, tc := range map[string]struct {
		row  store.PaymentAccount
		want bool
	}{
		"建立失敗、超過保存期":            {store.PaymentAccount{CreateCalledAt: &old, CreateFailedAt: failed}, true},
		"建立失敗、保存期內":             {store.PaymentAccount{CreateCalledAt: &recent, CreateFailedAt: failed}, false},
		"清理終局 unresolved、超過保存期": {store.PaymentAccount{CreateCalledAt: &old, PurgePendingAt: &old, PurgeBlockedAt: &old, PurgeBlockedReason: reason("unresolved_creation：x")}, true},
		"清理終局 unresolved、保存期內":  {store.PaymentAccount{CreateCalledAt: &recent, PurgePendingAt: &old, PurgeBlockedAt: &old, PurgeBlockedReason: reason("unresolved_creation：x")}, false},
		"清理終局其他原因、超過保存期":        {store.PaymentAccount{CreateCalledAt: &old, PurgePendingAt: &old, PurgeBlockedAt: &old, PurgeBlockedReason: reason("provider_refused：x")}, false},
		"清理中沒有終局、超過保存期":         {store.PaymentAccount{CreateCalledAt: &old, PurgePendingAt: &old}, false},
	} {
		if got := createUnresolved(tc.row, now); got != tc.want {
			t.Errorf("%s：createUnresolved=%v，預期 %v", name, got, tc.want)
		}
	}
}

func TestNewRequiresTheAuditLog(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("缺 Audit 沒有 panic")
		}
	}()
	New(Deps{DB: &db.DB{}, Events: events.NewBus(), Jobs: noopJobs{}, Now: time.Now, Logger: slog.Default()})
}
