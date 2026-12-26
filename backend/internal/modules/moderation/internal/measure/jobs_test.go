package measure

import (
	"maps"
	"reflect"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func TestCloseEndedPeriodicConfiguration(t *testing.T) {
	periodicJobs := New(Deps{DB: &db.DB{}, Now: time.Now}).PeriodicJobs()
	want := map[string]time.Duration{
		"seller.measure_close_ended_requests": 5 * time.Minute,
		"seller.reconcile_terminations":       time.Hour,
	}
	got := map[string]time.Duration{}
	for _, job := range periodicJobs {
		configuration := reflect.ValueOf(job).Elem()
		options := configuration.FieldByName("opts").Elem()
		id := options.FieldByName("ID").String()
		if !options.FieldByName("RunOnStart").Bool() {
			t.Fatalf("%s must run immediately after worker startup", id)
		}
		schedule := configuration.FieldByName("scheduleFunc").Elem().Elem()
		got[id] = time.Duration(schedule.FieldByName("interval").Int())
	}
	if !maps.Equal(got, want) {
		t.Fatalf("periodic jobs=%v", got)
	}
	if opts := (CloseEndedArgs{}).InsertOpts(); opts.UniqueOpts.ByPeriod != 5*time.Minute {
		t.Fatalf("uniqueness=%+v", opts.UniqueOpts)
	}
	if opts := (ReconcileTerminationsArgs{}).InsertOpts(); opts.UniqueOpts.ByPeriod != time.Hour {
		t.Fatalf("reconcile uniqueness=%+v", opts.UniqueOpts)
	}
}
