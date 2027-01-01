package account

import (
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestSessionTargetRequiresAnOpenExistingAccountOfTheConfiguredProvider(t *testing.T) {
	ext := "acct_1"
	now := time.Now()
	ok := store.PaymentAccount{StoreID: idfixture.Store(1), Provider: FakeName, ExternalAccountID: &ext, CreateCompletedAt: &now, RequirementCollection: string(model.CollectionPlatform), Status: string(model.PaymentUnderReview)}
	if got, err := sessionTarget(uitext.ZhTW, ok, FakeName); err != nil || got.ExternalAccountID == nil || *got.ExternalAccountID != ext {
		t.Fatalf("可開通的列：%+v %v", got, err)
	}
	for name, mutate := range map[string]func(*store.PaymentAccount){
		"關閉中":    func(r *store.PaymentAccount) { r.PurgePendingAt = &now },
		"沒有外部帳戶": func(r *store.PaymentAccount) { r.ExternalAccountID = nil; r.CreateCompletedAt = nil },
		"半建立（有 ID、第二步沒成功）": func(r *store.PaymentAccount) { r.CreateCompletedAt = nil },
		"provider 不符": func(r *store.PaymentAccount) { r.Provider = "other" },
		"被停用":         func(r *store.PaymentAccount) { r.Status = string(model.PaymentDisabled) },
	} {
		row := ok
		mutate(&row)
		if _, err := sessionTarget(uitext.ZhTW, row, FakeName); apperr.KindOf(err) != apperr.KindFailedPrecondition {
			t.Errorf("%s：err=%v", name, err)
		}
	}
}
