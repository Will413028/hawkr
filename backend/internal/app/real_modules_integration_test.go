//go:build integration

package app

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"log/slog"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/testkit/jobsfixture"
)

type realModules struct {
	modules  *assembly.Modules
	logger   *slog.Logger
	queue    *jobs.Client
	media    *media.Module
	accounts *identity.Module
	buyers   *buyer.Module
	payments *payment.Module
	sellers  *seller.Module
	matcher  *contentmatch.Module
	catalog  *catalog.Module
	ordering *ordering.Module
}

func newRealModules(t *testing.T, d *db.DB, bus *events.Bus) realModules {
	t.Helper()
	r := testResources(t, d, bus)
	r.Payment = paymenttest.Provider(paymenttest.NewFake())
	m := assembly.New(r)
	subscribeSanctions(bus, moderationOf(m).Sanctions())
	return realModules{modules: m, logger: m.Logger, queue: m.Jobs, media: m.Media, accounts: m.Identity, buyers: m.Buyer, payments: m.Payment, sellers: m.Seller, matcher: m.ContentMatch, catalog: m.Catalog, ordering: m.Ordering}
}

func queuedJobs(t *testing.T, d *db.DB, kind string) int {
	t.Helper()
	args, err := jobsfixture.Args(context.Background(), d, kind)
	if err != nil {
		t.Fatal(err)
	}
	return len(args)
}

func stagedImage(t *testing.T, med *media.Module, accountID ids.AccountID) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	staged, err := med.PutPublic(context.Background(), media.Uploader{AccountID: accountID}, &b)
	if err != nil {
		t.Fatal(err)
	}
	return staged.Token
}

func setFingerprint(t *testing.T, d *db.DB, assetID uuid.UUID, hash pdq.Hash, quality int16) {
	t.Helper()
	tag, err := d.Pool().Exec(context.Background(), `UPDATE media.assets SET pdq_hash = $2, pdq_quality = $3 WHERE id = $1`, assetID, hash[:], quality)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("設定資產 %s 的指紋：%d 列, %v", assetID, tag.RowsAffected(), err)
	}
}
