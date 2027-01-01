package profile

import (
	"log/slog"
	"reflect"
	"testing"
	"time"
)

func TestFirstExposedPeriodicConfiguration(t *testing.T) {
	periodicJobs := New(Deps{Logger: slog.New(slog.DiscardHandler)}).PeriodicJobs()
	if len(periodicJobs) != 1 {
		t.Fatalf("periodic jobs=%d", len(periodicJobs))
	}
	configuration := reflect.ValueOf(periodicJobs[0]).Elem()
	options := configuration.FieldByName("opts").Elem()
	if !options.FieldByName("RunOnStart").Bool() || options.FieldByName("ID").String() != "seller.stamp_first_exposed" {
		t.Fatal("first-exposed job must run immediately after worker startup")
	}
	schedule := configuration.FieldByName("scheduleFunc").Elem().Elem()
	if interval := time.Duration(schedule.FieldByName("interval").Int()); interval != 15*time.Minute {
		t.Fatalf("interval=%s", interval)
	}
	if opts := (StampFirstExposedArgs{}).InsertOpts(); opts.UniqueOpts.ByPeriod != 15*time.Minute {
		t.Fatalf("uniqueness=%+v", opts.UniqueOpts)
	}
}
