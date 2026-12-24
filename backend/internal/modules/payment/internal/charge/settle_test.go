package charge

import (
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
)

func TestTheDifferenceIsEntitledMinusMovedAndZeroInsideTheWaitingBand(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name                           string
		conservative, confirmed, moved int64
		want                           int64
		waiting                        bool
	}{
		{"nothing moved yet", 100, 100, 0, 100, false},
		{"already moved the entitlement", 100, 100, 100, 0, false},
		{"pending refund deducted from the transfer", 70, 100, 0, 70, false},
		{"moved the conservative amount, refund still pending", 70, 100, 70, 0, true},
		{"moved the confirmed amount", 70, 100, 100, 0, true},
		{"refund accepted after the full transfer", 70, 70, 100, -30, false},
		{"refund failed after the conservative transfer", 100, 100, 70, 30, false},
		{"fully refunded before any transfer", 0, 0, 0, 0, false},
		{"fully refunded after the transfer", 0, 0, 100, -100, false},
	} {
		e := entitlement{conservative: c.conservative, confirmed: c.confirmed, moved: c.moved, refundsUnsettled: true}
		if got := e.difference(); got != c.want {
			t.Errorf("%s：差額 %d，預期 %d", c.name, got, c.want)
		}
		if got := e.waitingForRefunds(); got != c.waiting {
			t.Errorf("%s：等退款 %v，預期 %v", c.name, got, c.waiting)
		}
	}
}

func TestADisputeWithholdsWhileOpenAndIsRecoveredOnlyOnceItCloses(t *testing.T) {
	t.Parallel()
	refunds := store.RefundTotalsRow{}
	for _, c := range []struct {
		name     string
		disputes store.DisputeTotalsRow
		moved    int64
		want     int64
	}{
		{"open before any transfer", store.DisputeTotalsRow{Withheld: 30}, 0, 67},
		{"open after the full transfer", store.DisputeTotalsRow{Withheld: 30}, 97, 0},
		{"lost after the full transfer", store.DisputeTotalsRow{Withheld: 30, Accepted: 30}, 97, -30},
		{"won after the recovery", store.DisputeTotalsRow{}, 67, 30},
		{"more than the order is worth", store.DisputeTotalsRow{Withheld: 500, Accepted: 500}, 97, -97},
	} {
		e := entitlementOf(97, refunds, c.disputes, store.MovedTotalsRow{Transferred: c.moved})
		if got := e.difference(); got != c.want {
			t.Errorf("%s：差額 %d，預期 %d", c.name, got, c.want)
		}
		if e.waitingForRefunds() {
			t.Errorf("%s：只有爭議時不算在等退款事實", c.name)
		}
	}
}

func TestTheRetryIntervalDoublesFromOneMinuteAndCapsAtOneHourWithoutAnAttemptLimit(t *testing.T) {
	t.Parallel()
	want := []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute, 32 * time.Minute, time.Hour, time.Hour}
	for i, w := range want {
		if got := retryDelay(int32(i + 1)); got != w {
			t.Errorf("第 %d 次：%v，預期 %v", i+1, got, w)
		}
	}
	if got := retryDelay(1000); got != time.Hour {
		t.Errorf("第 1000 次：%v，預期封頂 1 小時", got)
	}
}

func TestEveryRefusalReasonMapsToABlockedReason(t *testing.T) {
	t.Parallel()
	if refusalReason("PLATFORM_BALANCE") != "PLATFORM_BALANCE" || refusalReason("THROTTLED") != "PROVIDER_THROTTLED" {
		t.Fatal("拒絕原因對不到卡住原因")
	}
}
