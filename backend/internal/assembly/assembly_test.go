package assembly_test

import (
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
)

func resources(t *testing.T) assembly.Resources {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	keyring, err := media.ParseKeyring("k1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	if err != nil {
		t.Fatal(err)
	}
	registry, err := gcis.New(gcis.Config{BaseURL: "http://127.0.0.1:1", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return assembly.Resources{
		CoreResources: assembly.CoreResources{
			DB: &db.DB{}, Bus: events.NewBus(), Jobs: &jobs.Client{}, Logger: log, Now: time.Now, IdentityNow: time.Now,
			MediaStore: mediatest.NewMemoryStore().ObjectStore(), MediaKeyring: keyring, KYCMAC: sealtest.MAC(t), Registry: registry,
		},
		Images: llm.DisabledImage(), ImageMaxConcurrent: 1,
		Push: fcm.NewFakeSender(fcm.NewFake(log)), Mail: resend.NewFakeSender(resend.NewFake(log)),
	}
}

func model() llm.Model { return llm.NewFakeModel(llm.NewFake()) }

func assertEveryFieldSet(t *testing.T, v reflect.Value) {
	t.Helper()
	for i := range v.NumField() {
		field, value := v.Type().Field(i), v.Field(i)
		if field.Anonymous {
			assertEveryFieldSet(t, value)
			continue
		}
		if value.IsZero() {
			t.Errorf("%s.%s 沒有組裝", v.Type().Name(), field.Name)
		}
	}
}

func TestEveryAssembledFieldIsSet(t *testing.T) {
	shared := assembly.New(resources(t))
	assertEveryFieldSet(t, reflect.ValueOf(shared).Elem())
	assertEveryFieldSet(t, reflect.ValueOf(assembly.NewServe(shared, assembly.ServeResources{AssistantModel: model()})).Elem())
	assertEveryFieldSet(t, reflect.ValueOf(assembly.NewWorker(shared, assembly.WorkerResources{ProcurementModel: model()})).Elem())
}

func loggersIn(v reflect.Value, seen map[uintptr]bool, out *[]uintptr) {
	if v.Kind() == reflect.Interface && !v.IsNil() {
		loggersIn(v.Elem(), seen, out)
	}
	if v.Kind() == reflect.Struct {
		for i := range v.NumField() {
			loggersIn(v.Field(i), seen, out)
		}
	}
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return
	}
	if v.Type() == reflect.TypeFor[*slog.Logger]() {
		*out = append(*out, v.Pointer())
		return
	}
	if seen[v.Pointer()] || !strings.Contains(v.Type().Elem().PkgPath(), "/hawkr/backend/internal/") {
		return
	}
	seen[v.Pointer()] = true
	loggersIn(v.Elem(), seen, out)
}

func TestAssembledCatalogLogsThroughTheSharedLogger(t *testing.T) {
	r := resources(t)
	shared := assembly.New(r)
	var found []uintptr
	loggersIn(reflect.ValueOf(shared.Catalog), map[uintptr]bool{reflect.ValueOf(shared.Buyer).Pointer(): true}, &found)
	if len(found) == 0 {
		t.Fatal("走訪不到 catalog 的任何 logger")
	}
	if slices.ContainsFunc(found, func(logger uintptr) bool { return logger != reflect.ValueOf(r.Logger).Pointer() }) {
		t.Error("catalog 有元件沒拿到共用 logger")
	}
}

func mustPanic(t *testing.T, name, field string, build func()) {
	t.Helper()
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Errorf("%s：缺依賴時組裝要失敗", name)
			return
		}
		if !strings.Contains(fmt.Sprint(recovered), field) {
			t.Errorf("%s：panic = %v，預期點名 %s", name, recovered, field)
		}
	}()
	build()
}

func TestAssemblyFailsWithoutARequiredResource(t *testing.T) {
	mustPanic(t, "沒有事件匯流排", "Events", func() {
		r := resources(t)
		r.Bus = nil
		assembly.New(r)
	})
	mustPanic(t, "serve 沒有事件匯流排", "Events", func() {
		shared := assembly.New(resources(t))
		shared.Bus = nil
		assembly.NewServe(shared, assembly.ServeResources{AssistantModel: model()})
	})
	mustPanic(t, "serve 沒有助理模型", "LLM", func() {
		assembly.NewServe(assembly.New(resources(t)), assembly.ServeResources{})
	})
	mustPanic(t, "worker 沒有採購模型", "LLM", func() {
		assembly.NewWorker(assembly.New(resources(t)), assembly.WorkerResources{})
	})
}
