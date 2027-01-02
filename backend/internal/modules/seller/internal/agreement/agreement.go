package agreement

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Source struct {
	ClientIP, UserAgent string
}

type Subject struct {
	SubmissionReviewID *uuid.UUID
}

func Record(ctx context.Context, q *store.Queries, newID func() uuid.UUID, storeID ids.StoreID, accountID ids.AccountID, accepted []model.AgreementAcceptance, at time.Time, subject Subject, src Source) error {
	ip, ua := model.ClientIPAddr(src.ClientIP), model.UserAgentText(src.UserAgent)
	for _, a := range accepted {
		if err := q.InsertAgreementAcceptance(ctx, store.InsertAgreementAcceptanceParams{
			AcceptanceID: newID(), StoreID: storeID, Kind: string(a.Kind), Version: a.Version, AccountID: accountID,
			AcceptedAt: at, SubmissionReviewID: subject.SubmissionReviewID, ClientIp: ip, UserAgent: ua,
		}); err != nil {
			return err
		}
	}
	return nil
}
