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
	Sanctions   *moderation.Sanctions
	Procurement *procurement.Module
	Repost      *moderation.Repost
}

func NewWorker(m *Modules, r WorkerResources) *Worker {
	sanctions := moderation.NewSanctions(moderation.SanctionsDeps{
		Preservation: m.Preservation,
		Jobs:         m.Jobs, DB: m.DB, Events: m.Bus, Social: m.Social, Review: m.Review, IM: m.IM, Seller: m.Seller, Catalog: m.Catalog, Identity: m.Identity, Buyer: m.Buyer,
		Media: m.Media, Payment: m.Payment, Calendar: m.Calendar, ContentMatch: m.ContentMatch, Audit: m.Audit, Now: m.Now, Logger: m.Logger,
	})
	return &Worker{
		Sanctions:  sanctions,
		Repost:     moderation.NewRepost(moderation.RepostDeps{DB: m.DB, Jobs: m.Jobs, Catalog: m.Catalog, Social: m.Social, ContentMatch: m.ContentMatch, Sanctions: sanctions, Logger: m.Logger}),
		Moderation: moderation.NewRetention(moderation.RetentionDeps{Preservation: m.Preservation, DB: m.DB, Jobs: m.Jobs, Buyer: m.Buyer, Seller: m.Seller, Media: m.Media, Now: m.Now, Logger: m.Logger}),
		Procurement: procurement.NewWorker(procurement.WorkerDeps{
			Preservation: m.Preservation,
			DB:           m.DB, Now: m.Now, Logger: m.Logger, Events: m.Bus, Jobs: m.Jobs, Sellers: m.Seller, Orders: m.Ordering, Entitlements: m.Buyer, Media: m.Media, Catalog: m.Catalog, LLM: r.ProcurementModel,
		}),
	}
}
