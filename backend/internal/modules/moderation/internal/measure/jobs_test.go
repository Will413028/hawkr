package measure

import (
	"log/slog"
	"maps"
	"reflect"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func TestTerminationReconcilePeriodicConfiguration(t *testing.T) {
	periodicJobs := New(Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Now: time.Now}).PeriodicJobs()
	want := map[string]time.Duration{
		"moderation.reconcile_terminations": time.Hour,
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
	if opts := (ReconcileTerminationsArgs{}).InsertOpts(); opts.UniqueOpts.ByPeriod != time.Hour {
		t.Fatalf("reconcile uniqueness=%+v", opts.UniqueOpts)
	}
}
