package assembly

import (
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
)

type WorkerResources struct {
	ProcurementModel llm.Model
}

type Worker struct {
	Moderation  *moderation.Retention
	Procurement *procurement.Module
	Repost      *moderation.Repost
}

func NewWorker(m *Modules, r WorkerResources) *Worker {
	return &Worker{
		Repost:     moderation.NewRepost(moderation.RepostDeps{DB: m.DB, Catalog: m.Catalog, Social: m.Social, Seller: m.Seller}),
		Moderation: moderation.NewRetention(moderation.RetentionDeps{DB: m.DB, Jobs: m.Jobs, Buyer: m.Buyer, Seller: m.Seller, Now: m.Now, Logger: m.Logger}),
		Procurement: procurement.NewWorker(procurement.WorkerDeps{
			DB: m.DB, Now: m.Now, Logger: m.Logger, Events: m.Bus, Jobs: m.Jobs, Sellers: m.Seller, Orders: m.Ordering, Entitlements: m.Buyer, Media: m.Media, Catalog: m.Catalog, LLM: r.ProcurementModel,
		}),
	}
}
