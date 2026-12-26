package assembly

import (
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/accountsuspension"
	"github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/modules/content"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
)

type ServeResources struct {
	AssistantModel llm.Model
}

type Serve struct {
	Assistant   *assistant.Module
	Content     *content.Module
	Suspension  *accountsuspension.Module
	Moderation  *moderation.Module
	Procurement *procurement.Module
	ReviewQueue *reviewqueue.Module
}

func NewServe(m *Modules, r ServeResources) *Serve {
	d, bus, queue, log, now := m.DB, m.Bus, m.Jobs, m.Logger, m.Now
	s := &Serve{}
	s.Suspension = accountsuspension.New(accountsuspension.Deps{DB: d, Events: bus, Identity: m.Identity, Seller: m.Seller, Logger: log})
	s.Moderation = moderation.New(moderation.Deps{
		DB: d, Jobs: queue, Events: bus, Social: m.Social, Review: m.Review, IM: m.IM, Seller: m.Seller, Buyer: m.Buyer, Suspension: s.Suspension,
		Catalog: m.Catalog, Identity: m.Identity, Media: m.Media, Payment: m.Payment, Calendar: m.Calendar, ContentMatch: m.ContentMatch, Audit: m.Audit,
		NewID: uuid.NewV7, Now: now, Logger: log,
	})
	s.Content = content.New(content.Deps{DB: d, Social: m.Social, Products: m.Catalog, Media: m.Media, NewID: uuid.NewV7, Now: now, Logger: log})
	s.Assistant = assistant.New(assistant.Deps{DB: d, LLM: r.AssistantModel, Orders: m.Ordering, Sellers: m.Seller, Buyers: m.Buyer, Now: now})
	s.Procurement = procurement.New(procurement.Deps{DB: d, Now: now, Logger: log, Events: bus, Jobs: queue, Sellers: m.Seller, Orders: m.Ordering, Buyers: m.Buyer, Media: m.Media})
	s.ReviewQueue = reviewqueue.New(reviewqueue.Deps{DB: d})
	return s
}
