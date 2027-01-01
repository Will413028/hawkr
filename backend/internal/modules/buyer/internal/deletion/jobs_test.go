package deletion

import (
	"context"
	"reflect"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestCleanupPeriodicConfiguration(t *testing.T) {
	periodicJobs := New(Deps{Preservation: &preservation.Module{}, Buyers: func(context.Context, []ids.BuyerID) (map[ids.BuyerID]uuid.UUID, error) { return nil, nil }}).PeriodicJobs()
	if len(periodicJobs) != 1 {
		t.Fatalf("periodic jobs=%d", len(periodicJobs))
	}
	configuration := reflect.ValueOf(periodicJobs[0]).Elem()
	options := configuration.FieldByName("opts").Elem()
	if !options.FieldByName("RunOnStart").Bool() || options.FieldByName("ID").String() != "buyer.cleanup_pii" {
		t.Fatal("cleanup must run immediately after worker startup")
	}
	schedule := configuration.FieldByName("scheduleFunc").Elem().Elem()
	if interval := time.Duration(schedule.FieldByName("interval").Int()); interval != time.Hour {
		t.Fatalf("cleanup interval=%s", interval)
	}
	if options := (CleanupArgs{}).InsertOpts(); options.UniqueOpts.ByPeriod != time.Hour {
		t.Fatalf("cleanup uniqueness=%+v", options.UniqueOpts)
	}
}
