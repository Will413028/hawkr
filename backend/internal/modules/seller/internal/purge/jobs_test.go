package purge

import (
	"context"
	"reflect"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

func TestPeriodicConfiguration(t *testing.T) {
	periodicJobs := New(Deps{Preservation: &preservation.Module{}, Parties: unitParties(), DB: &db.DB{}, Now: time.Now}).PeriodicJobs()
	if len(periodicJobs) != 1 {
		t.Fatalf("periodic jobs=%d", len(periodicJobs))
	}
	configuration := reflect.ValueOf(periodicJobs[0]).Elem()
	options := configuration.FieldByName("opts").Elem()
	if !options.FieldByName("RunOnStart").Bool() || options.FieldByName("ID").String() != "seller.purge_pii" {
		t.Fatal("purge must run immediately after worker startup")
	}
	schedule := configuration.FieldByName("scheduleFunc").Elem().Elem()
	if interval := time.Duration(schedule.FieldByName("interval").Int()); interval != time.Hour {
		t.Fatalf("purge interval=%s", interval)
	}
	if opts := (Args{}).InsertOpts(); opts.UniqueOpts.ByPeriod != time.Hour {
		t.Fatalf("uniqueness=%+v", opts.UniqueOpts)
	}
	if retention.Period(retention.StoreClosure) != 4416*time.Hour || retention.Hours(retention.StoreClosure) != 4416 {
		t.Fatalf("retention=%s hours=%d", retention.Period(retention.StoreClosure), retention.Hours(retention.StoreClosure))
	}
}

func unitParties() retention.PartyAccounts {
	none := func(context.Context, []uuid.UUID) (map[uuid.UUID]ids.AccountID, error) { return nil, nil }
	buyers := func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) { return nil, nil }
	return retention.PartyAccounts{Buyers: buyers, Stores: none}
}
