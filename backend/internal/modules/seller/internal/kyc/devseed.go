package kyc

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (s *Service) SeedApproved(ctx context.Context, q *store.Queries, storeID ids.StoreID, in model.KYCDraftInput, now time.Time) (store.SellerKycApplication, uuid.UUID, error) {
	now = now.UTC()
	row, _, err := applyDraft(uitext.LocaleFrom(ctx), store.SellerKycApplication{ApplicationID: uuid.NewV7(), StoreID: storeID}, in, true, now)
	if err != nil {
		return store.SellerKycApplication{}, uuid.Nil(), err
	}
	draft, err := q.InsertKYCApplication(ctx, insertParams(row, now))
	if err != nil {
		return store.SellerKycApplication{}, uuid.Nil(), err
	}
	if err := s.p.syncHashes(ctx, q, nil, draft, now); err != nil {
		return store.SellerKycApplication{}, uuid.Nil(), err
	}
	submitted, err := q.TransitionKYCApplication(ctx, store.TransitionKYCApplicationParams{
		ApplicationID: draft.ApplicationID, ExpectedVersion: draft.Version, FromStatus: string(model.KYCStatusDraft),
		ToStatus: string(model.KYCStatusSubmitted), SubmittedAt: &now, Now: now,
	})
	if err != nil {
		return store.SellerKycApplication{}, uuid.Nil(), fmt.Errorf("seller：種子申請轉成送出：%w", err)
	}
	submit, err := q.InsertKYCReview(ctx, reviewParams(submitted.ApplicationID, model.ReviewSubmit, nil, "", "", nil, now))
	if err != nil {
		return store.SellerKycApplication{}, uuid.Nil(), fmt.Errorf("seller：種子申請的送出紀錄：%w", err)
	}
	approved, err := q.TransitionKYCApplication(ctx, store.TransitionKYCApplicationParams{
		ApplicationID: submitted.ApplicationID, ExpectedVersion: submitted.Version, FromStatus: string(model.KYCStatusSubmitted),
		ToStatus: string(model.KYCStatusApproved), DecidedAt: &now, Now: now,
	})
	if err != nil {
		return store.SellerKycApplication{}, uuid.Nil(), fmt.Errorf("seller：種子申請轉成核准：%w", err)
	}
	return approved, submit.ReviewID, nil
}
