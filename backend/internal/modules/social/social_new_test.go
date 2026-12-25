package social

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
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
