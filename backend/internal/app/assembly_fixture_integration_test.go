//go:build integration

package app

import (
	"context"
	"encoding/base64"
	"log/slog"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
)

func testResources(t *testing.T, d *db.DB, bus *events.Bus) assembly.Resources {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	queue, err := jobs.NewInsertOnly(d, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	keyring, err := media.ParseKeyring("k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	registry, err := gcis.New(gcis.Config{BaseURL: "http://127.0.0.1:1", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return assembly.Resources{
		CoreResources: assembly.CoreResources{
			DB: d, Bus: bus, Jobs: queue, Logger: log, Now: time.Now, IdentityNow: time.Now,
			MediaStore: mediatest.NewMemoryStore().ObjectStore(), MediaKeyring: keyring, KYCMAC: sealtest.MAC(t), Registry: registry,
		},
		Images: llm.DisabledImage(), ImageMaxConcurrent: 1,
		Push: fcm.NewFakeSender(fcm.NewFake(log)), Mail: resend.NewFakeSender(resend.NewFake(log)),
		SuppressionKeys: notification.SuppressionKeys{Current: []byte(devSuppressionKey)},
	}
}

func clockedResources(t *testing.T, d *db.DB, bus *events.Bus, now func() time.Time) assembly.Resources {
	t.Helper()
	r := testResources(t, d, bus)
	r.Now, r.IdentityNow = now, now
	return r
}

func newTestServe(t *testing.T, m *assembly.Modules, model llm.Model) *assembly.Serve {
	t.Helper()
	serve := assembly.NewServe(m, assembly.ServeResources{AssistantModel: model})
	t.Cleanup(func() { _ = serve.Assistant.Shutdown(context.Background()) })
	return serve
}

func fakeModel() llm.Model {
	return llm.NewFakeModel(llm.NewFake())
}
