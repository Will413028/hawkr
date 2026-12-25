package social

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestAModuleLeftOutOfTheAssemblyFailsExplicitly(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	p := portsOf(Deps{NewID: uuid.NewV7, Now: time.Now})
	if p.Fingerprints != nil || p.ContentMatch != nil || p.MatchCandidates != nil || p.MeasureLinkedAccountIDs != nil ||
		p.HasOpenMatchReview != nil || p.AssessRepost != nil || p.StoreAccount != nil {
		t.Fatalf("沒給的模組不能變成可用的依賴：%+v", p)
	}
	_, confirm := p.Media.Confirm(ctx, media.Uploader{}, "", "")
	_, secure := p.Media.CopyToSecure(ctx, media.Uploader{}, uuid.NewV7())
	_, account := p.Buyers.AccountIDByBuyerID(ctx, 1)
	_, store := p.Stores.Store(ctx, 1)
	_, blocked := p.StoreBlocks.StoreBlocksBuyer(ctx, 1, 1)
	for name, err := range map[string]error{
		"Confirm": confirm, "CopyToSecure": secure, "MarkDeleted": p.Media.MarkDeleted(ctx, nil),
		"LockActive": p.Buyers.LockActive(ctx, 1), "AccountIDByBuyerID": account, "Store": store, "StoreBlocksBuyer": blocked,
		"VerifyProduct": p.Products.VerifyProduct(ctx, uuid.NewV7(), 1), "Enqueue": p.Jobs.Enqueue(ctx, nil, nil),
	} {
		if !errors.Is(err, errUnassembled) {
			t.Errorf("%s = %v，要回沒有接上的錯誤", name, err)
		}
	}
}

func TestNewRequiresEveryModuleItAsks(t *testing.T) {
	t.Parallel()
	full := func() Deps {
		return Deps{Media: &media.Module{}, ContentMatch: &contentmatch.Module{}, Jobs: &jobs.Client{}, Buyers: &buyer.Module{}, Sellers: &seller.Module{}, Catalog: &catalog.Module{}, NewID: uuid.NewV7, Now: time.Now}
	}
	if err := full().validate(); err != nil {
		t.Fatalf("接齊的組裝：%v", err)
	}
	for name, drop := range map[string]func(*Deps){
		"Media": func(d *Deps) { d.Media = nil }, "ContentMatch": func(d *Deps) { d.ContentMatch = nil }, "Jobs": func(d *Deps) { d.Jobs = nil },
		"Buyers": func(d *Deps) { d.Buyers = nil }, "Sellers": func(d *Deps) { d.Sellers = nil }, "Catalog": func(d *Deps) { d.Catalog = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := full()
			drop(&d)
			defer func() {
				if err, ok := recover().(error); !ok || !strings.Contains(err.Error(), "Deps."+name) {
					t.Errorf("漏接 %s：%v，預期啟動時就失敗", name, err)
				}
			}()
			New(d)
		})
	}
}
