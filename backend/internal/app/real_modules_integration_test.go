//go:build integration

package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/testkit/jobsfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type realModules struct {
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

func newTestMedia(t *testing.T, d *db.DB, queue *jobs.Client, log *slog.Logger) *media.Module {
	t.Helper()
	keks := "k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32))
	med, err := newMediaWithStore(mediaSettings{keks: keks}, mediatest.NewMemoryStore().ObjectStore(), d, queue, log)
	if err != nil {
		t.Fatal(err)
	}
	return med
}

func newTestRegistry(t *testing.T) *gcis.Client {
	t.Helper()
	registry, err := gcis.New(gcis.Config{BaseURL: "http://127.0.0.1:1", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return registry
}

func newRealModules(t *testing.T, d *db.DB, bus *events.Bus) realModules {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	queue, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	med := newTestMedia(t, d, queue, logger)
	audit := adminaudit.New(d, time.Now)
	calendar := bizcalendar.New(d, audit)
	matcher := contentmatch.New(d, time.Now, uuid.NewV7)
	accounts := identity.New(identity.Deps{Jobs: queue, DB: d, Events: bus, Now: time.Now, Logger: logger})
	reads := catalog.NewReader(d, time.Now)
	buyers := buyer.New(buyer.Deps{DB: d, Events: bus, Media: med, SKUs: catalogSKUGuard{reads}, Jobs: queue, Now: time.Now, Logger: logger})
	payments := newPayment(d, bus, queue, newInbox(d, queue, logger), paymenttest.Provider(paymenttest.NewFake()), nil, accounts, logger)
	sellers := newSeller(d, bus, queue, buyers, accounts, med, sellerProducts{catalog: reads}, sealtest.MAC(t), payments, newTestRegistry(t), logger, calendar, matcher, audit)
	cat := newCatalog(d, bus, queue, med, buyers, sellers, matcher, time.Now)
	coupons := newCoupon(d, queue, sellers, buyers, bus)
	carts := newCart(d, queue, cat, sellers, buyers)
	orders := newOrdering(d, bus, queue, calendar, buyers, sellers, cat, carts, coupons, payments, med, logger)
	return realModules{logger: logger, queue: queue, media: med, accounts: accounts, buyers: buyers, payments: payments, sellers: sellers, matcher: matcher, catalog: cat, ordering: orders}
}

func (r realModules) newDeletion(d *db.DB, bus *events.Bus) *offboarding.Module {
	return offboarding.New(offboarding.Deps{DB: d, Buyer: r.buyers, Seller: r.sellers, Identity: r.accounts, Ordering: r.ordering, Events: bus, Jobs: r.queue, Now: time.Now, NewID: uuid.NewV7, Logger: r.logger})
}

func queuedJobs(t *testing.T, d *db.DB, kind string) int {
	t.Helper()
	args, err := jobsfixture.Args(context.Background(), d, kind)
	if err != nil {
		t.Fatal(err)
	}
	return len(args)
}

func stagedImage(t *testing.T, med *media.Module, accountID int64) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	staged, err := med.PutPublic(context.Background(), media.Uploader{ID: accountID}, &b)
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

type catalogStack struct {
	queue   *jobs.Client
	media   *media.Module
	sellers *seller.Module
	matcher *contentmatch.Module
	catalog *catalog.Module
}

func newCatalogStack(t *testing.T, d *db.DB, bus *events.Bus, buyers *buyer.Module, now func() time.Time) catalogStack {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	queue, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	med, err := sellerfixture.NewMedia(d, queue, sellerfixture.NewMemoryStore(), now, logger)
	if err != nil {
		t.Fatal(err)
	}
	audit := adminaudit.New(d, now)
	matcher := contentmatch.New(d, now, uuid.NewV7)
	sellers := seller.New(seller.Deps{
		DB: d, Events: bus, Jobs: queue, Identity: identity.New(identity.Deps{Jobs: jobs.NewDiscard(), DB: d, Events: bus, Now: now, Logger: logger}), Media: med, KYCMAC: sealtest.MAC(t),
		ProductStores: sellerProducts{catalog: catalog.NewReader(d, now)}, Registry: seller.NewRegistry(newTestRegistry(t)), Now: now, Logger: logger,
		Calendar: bizcalendar.New(d, audit), ContentMatch: matcher, Audit: audit, Payment: sellerfixture.NewPayment(d, bus, queue, now, logger),
	})
	return catalogStack{queue: queue, media: med, sellers: sellers, matcher: matcher, catalog: newCatalog(d, bus, queue, med, buyers, sellers, matcher, now)}
}
