package sellerside

import (
	"context"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/quote"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (s Service) Withdraw(ctx context.Context, storeID ids.StoreID, publicationID ids.RfqPublicationID, responseID ids.SellerResponseID, expectedVersion, reasonCodeRaw string) (model.ResponseClosure, error) {
	if err := s.check(); err != nil {
		return model.ResponseClosure{}, err
	}
	expected, err := ParseVersion("expected_seller_response_version", expectedVersion)
	if err != nil {
		return model.ResponseClosure{}, err
	}
	if expected == 0 {
		return model.ResponseClosure{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "expected_seller_response_version is required").On("expected_seller_response_version")
	}
	reason, err := reasonCode(reasonCodeRaw)
	if err != nil {
		return model.ResponseClosure{}, err
	}
	var out model.ResponseClosure
	err = s.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.guardWrite(ctx, storeID); err != nil {
			return err
		}
		q := store.New(s.DB.Conn(ctx))
		v, err := loadView(ctx, q, storeID, publicationID)
		if err != nil {
			return err
		}
		resp, err := s.lock(ctx, q, storeID, publicationID)
		if err != nil {
			return err
		}
		if resp.ID != responseID {
			return notFound(uitext.LocaleFrom(ctx))
		}
		if resp.WithdrawnVersion != nil && *resp.WithdrawnVersion == expected {
			out = closureOf(resp)
			return nil
		}
		now, err := checkWithdrawable(ctx, q, resp, v, s.Now)
		if err != nil {
			return err
		}
		if resp.LatestVersion != expected {
			return quote.VersionConflict("the seller response changed", quote.TargetSellerResponse)
		}
		n, err := q.WithdrawSellerResponse(ctx, store.WithdrawSellerResponseParams{ID: resp.ID, Version: expected, ReasonCode: reason, Now: now})
		if err != nil {
			return fmt.Errorf("sellerside：撤回回價 %s：%w", resp.ID, err)
		}
		if n != 1 {
			return fmt.Errorf("sellerside：回價 %s 的版本在鎖內被改動", resp.ID)
		}
		resp.WithdrawnVersion = &expected
		out = closureOf(resp)
		return nil
	})
	return out, err
}

func (s Service) Decline(ctx context.Context, storeID ids.StoreID, publicationID ids.RfqPublicationID, reasonCodeRaw string) (model.ResponseClosure, error) {
	if err := s.check(); err != nil {
		return model.ResponseClosure{}, err
	}
	reason, err := reasonCode(reasonCodeRaw)
	if err != nil {
		return model.ResponseClosure{}, err
	}
	var out model.ResponseClosure
	err = s.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.guardWrite(ctx, storeID); err != nil {
			return err
		}
		q := store.New(s.DB.Conn(ctx))
		if _, err := loadView(ctx, q, storeID, publicationID); err != nil {
			return err
		}
		resp, err := s.ensureAndLock(ctx, q, storeID, publicationID)
		if err != nil {
			return err
		}
		if resp.WriteClosedAt == nil {
			now := s.Now()
			n, err := q.DeclineSellerResponse(ctx, store.DeclineSellerResponseParams{ID: resp.ID, ReasonCode: reason, Now: now})
			if err != nil {
				return fmt.Errorf("sellerside：婉拒詢價 %s：%w", publicationID, err)
			}
			if n != 1 {
				return fmt.Errorf("sellerside：回價 %s 的狀態在鎖內被改動", resp.ID)
			}
			declined := model.WriteClosedDeclined
			resp.WriteClosedAt, resp.WriteClosedReason = &now, &declined
		}
		out = closureOf(resp)
		return nil
	})
	return out, err
}
