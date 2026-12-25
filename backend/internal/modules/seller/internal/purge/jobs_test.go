package purge

import (
	"context"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"reflect"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

func TestPeriodicConfiguration(t *testing.T) {
	periodicJobs := New(Deps{Parties: unitParties(), DB: &db.DB{}, Now: time.Now}).PeriodicJobs()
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
	if retention.Period(retention.StoreClosure) != 4416*time.Hour || retention.Hours(retention.StoreClosure) != 4416 || model.AppealWindowHours != 4416 {
		t.Fatalf("retention=%s hours=%d appeal=%d", retention.Period(retention.StoreClosure), retention.Hours(retention.StoreClosure), model.AppealWindowHours)
	}
}

func unitParties() preservation.PartyAccounts {
	none := func(context.Context, []int64) (map[int64]int64, error) { return nil, nil }
	return preservation.PartyAccounts{Buyers: none, Stores: none}
}
