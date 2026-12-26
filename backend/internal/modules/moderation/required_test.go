package moderation

import (
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/accountsuspension"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestNewNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() Deps {
		return Deps{
			DB:         &db.DB{},
			Jobs:       &jobs.Client{},
			Events:     events.NewBus(),
			Social:     &social.Module{},
			Review:     &review.Module{},
			IM:         &im.Module{},
			Seller:     &seller.Module{},
			Buyer:      &buyer.Module{},
			Suspension: &accountsuspension.Module{},
			NewID:      uuid.NewV7,
			Now:        time.Now,
		}
	}
	New(complete())
	for name, drop := range map[string]func(*Deps){
		"DB":         func(d *Deps) { d.DB = nil },
		"Jobs":       func(d *Deps) { d.Jobs = nil },
		"Events":     func(d *Deps) { d.Events = nil },
		"Social":     func(d *Deps) { d.Social = nil },
		"Review":     func(d *Deps) { d.Review = nil },
		"IM":         func(d *Deps) { d.IM = nil },
		"Seller":     func(d *Deps) { d.Seller = nil },
		"Buyer":      func(d *Deps) { d.Buyer = nil },
		"Suspension": func(d *Deps) { d.Suspension = nil },
		"NewID":      func(d *Deps) { d.NewID = nil },
		"Now":        func(d *Deps) { d.Now = nil },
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
			DB:     &db.DB{},
			Jobs:   &jobs.Client{},
			Buyer:  &buyer.Module{},
			Seller: &seller.Module{},
			Now:    time.Now,
		}
	}
	NewRetention(complete())
	for name, drop := range map[string]func(*RetentionDeps){
		"DB":     func(d *RetentionDeps) { d.DB = nil },
		"Jobs":   func(d *RetentionDeps) { d.Jobs = nil },
		"Buyer":  func(d *RetentionDeps) { d.Buyer = nil },
		"Seller": func(d *RetentionDeps) { d.Seller = nil },
		"Now":    func(d *RetentionDeps) { d.Now = nil },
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
		return RepostDeps{DB: &db.DB{}, Catalog: &catalog.Module{}, Social: &social.Module{}, Seller: &seller.Module{}}
	}
	NewRepost(complete())
	for name, drop := range map[string]func(*RepostDeps){
		"DB":      func(d *RepostDeps) { d.DB = nil },
		"Catalog": func(d *RepostDeps) { d.Catalog = nil },
		"Social":  func(d *RepostDeps) { d.Social = nil },
		"Seller":  func(d *RepostDeps) { d.Seller = nil },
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
