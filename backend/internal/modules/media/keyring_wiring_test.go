package media_test

import (
	"errors"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/storage"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func wiringDeps(ring *media.Keyring) media.Deps {
	return media.Deps{
		Logger: slog.New(slog.DiscardHandler),
		DB:     &db.DB{}, Jobs: jobs.NewDiscard(), Store: mediatest.NewStore(storage.NewFake()), NewID: uuid.NewV7, Now: time.Now, Keyring: ring,
	}
}

func TestNew_PassesTheKeyringToTheUploadService(t *testing.T) {
	ring, err := media.ParseKeyring("k1:AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE=")
	if err != nil {
		t.Fatal(err)
	}
	with := media.New(wiringDeps(ring))
	_, err = with.BeginSecureUpload(t.Context(), media.Uploader{AccountID: idfixture.Account(1001)}, 0)
	if errors.Is(err, media.ErrNoKeyring) || apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("有 keyring：err = %v，預期 invalid_input（大小 0）", err)
	}
	without := media.New(wiringDeps(nil))
	if _, err := without.BeginSecureUpload(t.Context(), media.Uploader{AccountID: idfixture.Account(1001)}, 0); !errors.Is(err, media.ErrNoKeyring) {
		t.Fatalf("沒有 keyring：err = %v，預期 ErrNoKeyring", err)
	}
}
