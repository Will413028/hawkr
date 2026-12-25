package social_test

import (
	"context"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social"
)

type noBlocks struct{}

func (noBlocks) StoreBlocksBuyer(context.Context, int64, int64) (bool, error) { return false, nil }

func TestNewRequiresAnAuthorizerForEveryScheduleKind(t *testing.T) {
	t.Parallel()
	allow := social.ScheduleAuthorizerFunc(func(context.Context, social.ScheduledPublish) error { return nil })
	for _, kind := range social.ScheduleKindValues() {
		if kind == social.ScheduleByOwner {
			continue
		}
		func() {
			defer func() {
				r := recover()
				if r == nil {
					t.Fatalf("缺 %s 的授權實作要失敗", kind)
				}
				if err, ok := r.(error); !ok || !strings.Contains(err.Error(), string(kind)) {
					t.Fatalf("錯誤要指出缺哪一種：%v", r)
				}
			}()
			social.New(social.Deps{Parties: unitParties(), StoreBlocks: noBlocks{}, NewID: uuid.NewV7, Now: time.Now, ScheduleAuthorizers: map[social.ScheduleKind]social.ScheduleAuthorizer{social.ScheduleByOwner: allow}})
		}()
	}
}

func unitParties() preservation.PartyAccounts {
	none := func(context.Context, []int64) (map[int64]int64, error) { return nil, nil }
	return preservation.PartyAccounts{Buyers: none, Stores: none}
}
