package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"
	"uuid"

	httpsocial "github.com/Will413028/hawkr/backend/internal/httpapi/social"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type socialCards struct{ catalog *catalog.Module }

func (a socialCards) Cards(ctx context.Context, ids []uuid.UUID, includeInactive bool) (map[uuid.UUID]httpsocial.ProductInfo, error) {
	items, err := a.catalog.ProductCards(ctx, time.Now(), ids, includeInactive)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]httpsocial.ProductInfo, len(items))
	for id, item := range items {
		out[id] = socialProductInfo(item)
	}
	return out, nil
}

func socialProductInfo(item catalog.ProductCard) httpsocial.ProductInfo {
	return httpsocial.ProductInfo{
		ID: item.ID, StoreID: item.StoreID, Name: item.Title, ImageKey: item.CoverKey,
		MinPrice: item.MinPrice, MaxPrice: item.MaxPrice, Currency: item.Currency,
		Available: item.Visible && item.Status == catalog.StatusActive && item.TotalStock > 0,
	}
}

func newSocial(d *db.DB, bus *events.Bus, jc *jobs.Client, buyers *buyer.Module, sellers *seller.Module, med *media.Module, matcher *contentmatch.Module, products *catalog.Module, log *slog.Logger) *social.Module {
	return social.New(social.Deps{
		DB: d, Events: bus, Media: med, ContentMatch: matcher, Jobs: jc, Buyers: buyers, Sellers: sellers, Catalog: products,
		NewID: uuid.NewV7, Now: time.Now, Logger: log,
	})
}

func subscribeSocial(bus *events.Bus, m *social.Module) {
	events.Subscribe(bus, m.OnBuyerDeletionRequested)
	events.Subscribe(bus, m.OnBuyerDeleted)
	events.SubscribeNamed(bus, "social.buyer_erasable", m.OnBuyerErasable)
	events.Subscribe(bus, m.OnStoreRetired)
	events.Subscribe(bus, m.OnMeasureCreated)
	events.Subscribe(bus, m.OnMeasureRevoked)
	events.Subscribe(bus, m.OnMatchReviewOpened)
	events.Subscribe(bus, m.OnMatchReviewClosed)
}

func runSocialRecount(ctx context.Context, out io.Writer) error {
	e := config.NewEnv()
	dbc := dbConfig(e)
	if err := e.Err(); err != nil {
		return err
	}
	d, err := db.Open(ctx, dbc)
	if err != nil {
		return err
	}
	defer d.Close()
	jc, err := jobs.NewInsertOnly(d)
	if err != nil {
		return err
	}
	m := social.NewRecounter(social.RecounterDeps{DB: d, Events: events.NewBus(), Jobs: jc, Stores: seller.NewReader(d, time.Now), Now: time.Now, Logger: newLogger()})
	rep, err := m.RecountAll(ctx)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "重算：貼文 %d、留言 %d、討論區留言 %d；漂移 %d\n", rep.Posts, rep.Comments, rep.ForumEntries, rep.Drifted)
	for _, drift := range rep.Drifts {
		_, _ = fmt.Fprintf(out, "  %s %s：%v → %v\n", drift.Kind, drift.ID, drift.Before, drift.After)
	}
	return nil
}
