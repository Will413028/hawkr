package measure

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (s *Service) CreatableKinds(ctx context.Context, storeID ids.StoreID, takedown bool) ([]sanction.MeasureKind, error) {
	var out []sanction.MeasureKind
	err := s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		out = nil
		now := s.now()
		view, err := s.d.Stores.StoreView(ctx, storeID, now)
		if err != nil {
			return err
		}
		if len(view.ActionUnavailableReasons(seller.StoreActionCreateMeasure)) == 0 {
			out = append(out, sanction.MeasureWarning, sanction.MeasureSuspension)
			if takedown {
				out = append(out, sanction.MeasureContentTakedown)
			}
		}
		latest, err := s.d.Stores.LatestStoreStanding(ctx, view.AccountID)
		if err != nil {
			return err
		}
		for _, ground := range sanction.AvailableTerminationGrounds(seller.TerminationTarget{
			Closed: view.Status == seller.Closed, LatestOfAccount: latest.StoreID == view.StoreID,
		}) {
			if ground.ViolationRequirement() != seller.ViolationForbidden {
				out = append(out, sanction.MeasureTermination)
				break
			}
		}
		return nil
	})
	return out, err
}
