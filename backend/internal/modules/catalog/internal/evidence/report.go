package evidence

import (
	"context"
	"errors"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

type ReportInput struct {
	ProductID  uuid.UUID
	AccountID  int64
	CapturedAt time.Time
}

type Target struct {
	tx         db.DBTX
	product    model.Product
	accountID  int64
	capturedAt time.Time
}

func (t Target) StoreID() int64 { return t.product.StoreID }

func (s *Service) LockReportTarget(ctx context.Context, in ReportInput) (Target, error) {
	tx, ok := db.TxFrom(ctx)
	if !ok {
		return Target{}, errors.New("catalog: report evidence target lock requires the caller's transaction")
	}
	if in.AccountID <= 0 || in.CapturedAt.IsZero() {
		return Target{}, errors.New("catalog: invalid report evidence freeze input")
	}
	product, err := s.products.LockForReport(ctx, in.ProductID)
	if err != nil {
		return Target{}, err
	}
	if product.FirstPublishedAt == nil {
		return Target{}, model.ErrProductNotFound
	}
	return Target{tx: tx, product: product, accountID: in.AccountID, capturedAt: in.CapturedAt}, nil
}

func (s *Service) FreezeReport(ctx context.Context, current Target, caseID uuid.UUID) (Snapshot, error) {
	if tx, ok := db.TxFrom(ctx); !ok || current.tx != tx {
		return Snapshot{}, errors.New("catalog: report evidence freeze requires the transaction that locked the target")
	}
	if caseID == uuid.Nil() {
		return Snapshot{}, errors.New("catalog: report capture returned an empty case id")
	}
	holder := preservation.Holder{Kind: preservation.HolderReportCase, ID: caseID}
	id, err := s.freezeCurrent(ctx, current.product, holder, current.accountID, current.capturedAt.UTC())
	if err != nil {
		return Snapshot{}, err
	}
	return s.Get(ctx, id)
}
