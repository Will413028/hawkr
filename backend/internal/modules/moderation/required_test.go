package moderation

import (
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestNewNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() Deps {
		return Deps{
			Logger:       slog.New(slog.DiscardHandler),
			Preservation: &preservation.Module{},
			DB:           &db.DB{},
			Jobs:         &jobs.Client{},
			Events:       events.NewBus(),
			Social:       &social.Module{},
			Review:       &review.Module{},
			IM:           &im.Module{},
			Seller:       &seller.Module{},
			Buyer:        &buyer.Module{},
			Catalog:      &catalog.Module{},
			Identity:     &identity.Module{},
			Media:        &media.Module{},
			Payment:      &payment.Module{},
			Calendar:     &bizcalendar.Store{},
			Orders:       &ordering.Reader{},

			ContentMatch: &contentmatch.Module{},
			NewID:        uuid.NewV7,
			Now:          time.Now,
		}
	}
	New(complete())
	for name, drop := range map[string]func(*Deps){
		"Preservation": func(d *Deps) { d.Preservation = nil },
		"DB":           func(d *Deps) { d.DB = nil },
		"Jobs":         func(d *Deps) { d.Jobs = nil },
		"Events":       func(d *Deps) { d.Events = nil },
		"Social":       func(d *Deps) { d.Social = nil },
		"Review":       func(d *Deps) { d.Review = nil },
		"IM":           func(d *Deps) { d.IM = nil },
		"Seller":       func(d *Deps) { d.Seller = nil },
		"Buyer":        func(d *Deps) { d.Buyer = nil },
		"Catalog":      func(d *Deps) { d.Catalog = nil },
		"Identity":     func(d *Deps) { d.Identity = nil },
		"Media":        func(d *Deps) { d.Media = nil },
		"Payment":      func(d *Deps) { d.Payment = nil },
		"Calendar":     func(d *Deps) { d.Calendar = nil },
		"Orders":       func(d *Deps) { d.Orders = nil },

		"ContentMatch": func(d *Deps) { d.ContentMatch = nil },
		"NewID":        func(d *Deps) { d.NewID = nil },
		"Now":          func(d *Deps) { d.Now = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "moderation.New：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			New(d)
		})
	}
}

func TestNewRetentionNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() RetentionDeps {
		return RetentionDeps{
			Logger:       slog.New(slog.DiscardHandler),
			Preservation: &preservation.Module{},
			DB:           &db.DB{},
			Jobs:         &jobs.Client{},
			Buyer:        &buyer.Module{},
			Seller:       &seller.Module{},
			Media:        &media.Module{},
			Now:          time.Now,
		}
	}
	NewRetention(complete())
	for name, drop := range map[string]func(*RetentionDeps){
		"Preservation": func(d *RetentionDeps) { d.Preservation = nil },
		"DB":           func(d *RetentionDeps) { d.DB = nil },
		"Jobs":         func(d *RetentionDeps) { d.Jobs = nil },
		"Buyer":        func(d *RetentionDeps) { d.Buyer = nil },
		"Seller":       func(d *RetentionDeps) { d.Seller = nil },
		"Media":        func(d *RetentionDeps) { d.Media = nil },
		"Now":          func(d *RetentionDeps) { d.Now = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "moderation.NewRetention：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			NewRetention(d)
		})
	}
}

func TestNewRepostNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() RepostDeps {
		return RepostDeps{DB: &db.DB{}, Jobs: &jobs.Client{}, Catalog: &catalog.Module{}, Social: &social.Module{}, ContentMatch: &contentmatch.Module{}, Sanctions: &Sanctions{}, Logger: slog.New(slog.DiscardHandler)}
	}
	NewRepost(complete())
	for name, drop := range map[string]func(*RepostDeps){
		"DB":           func(d *RepostDeps) { d.DB = nil },
		"Catalog":      func(d *RepostDeps) { d.Catalog = nil },
		"Social":       func(d *RepostDeps) { d.Social = nil },
		"Jobs":         func(d *RepostDeps) { d.Jobs = nil },
		"ContentMatch": func(d *RepostDeps) { d.ContentMatch = nil },
		"Sanctions":    func(d *RepostDeps) { d.Sanctions = nil },
		"Logger":       func(d *RepostDeps) { d.Logger = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "moderation.NewRepost：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			NewRepost(d)
		})
	}
}

func TestNewSanctionsNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() SanctionsDeps {
		return SanctionsDeps{
			Logger:       slog.New(slog.DiscardHandler),
			Preservation: &preservation.Module{},
			DB:           &db.DB{}, Jobs: &jobs.Client{}, Events: events.NewBus(), Social: &social.Module{}, Review: &review.Module{}, IM: &im.Module{}, Seller: &seller.Module{},
			Catalog: &catalog.Module{}, Identity: &identity.Module{}, Buyer: &buyer.Module{}, Media: &media.Module{}, Payment: &payment.Module{}, Calendar: &bizcalendar.Store{}, ContentMatch: &contentmatch.Module{}, Now: time.Now,
		}
	}
	NewSanctions(complete())
	for name, drop := range map[string]func(*SanctionsDeps){
		"Preservation": func(d *SanctionsDeps) { d.Preservation = nil },
		"DB":           func(d *SanctionsDeps) { d.DB = nil },
		"Jobs":         func(d *SanctionsDeps) { d.Jobs = nil },
		"Events":       func(d *SanctionsDeps) { d.Events = nil },
		"Buyer":        func(d *SanctionsDeps) { d.Buyer = nil },
		"Social":       func(d *SanctionsDeps) { d.Social = nil },
		"Review":       func(d *SanctionsDeps) { d.Review = nil },
		"IM":           func(d *SanctionsDeps) { d.IM = nil },
		"Seller":       func(d *SanctionsDeps) { d.Seller = nil },
		"Catalog":      func(d *SanctionsDeps) { d.Catalog = nil },
		"Identity":     func(d *SanctionsDeps) { d.Identity = nil },
		"Media":        func(d *SanctionsDeps) { d.Media = nil },
		"Payment":      func(d *SanctionsDeps) { d.Payment = nil },
		"Calendar":     func(d *SanctionsDeps) { d.Calendar = nil },
		"ContentMatch": func(d *SanctionsDeps) { d.ContentMatch = nil },
		"Now":          func(d *SanctionsDeps) { d.Now = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "moderation.NewSanctions：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			NewSanctions(d)
		})
	}
}
