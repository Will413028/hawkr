package governance

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/retain"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Deps struct {
	DB     *db.DB
	Audit  *adminaudit.Log
	Events *events.Bus
	Media  sanction.Media

	Identity     Accounts
	Stores       *seller.Module
	Evidence     OrderEvidence
	Now          func() time.Time
	Preservation *preservation.Module
	Snapshots    SnapshotImages
}

type SnapshotImages interface {
	SnapshotImageIDs(ctx context.Context, ownerKind string, snapshotID uuid.UUID) ([]ids.AssetID, error)
}

type OrderEvidence interface {
	CaptureOrderEvidence(context.Context, contentaction.OrderCapture) error
	ExtendOrderEvidence(context.Context, contentaction.OrderHold) ([]ids.ProductID, error)
	ReleaseOrderEvidence(context.Context, ids.AuthorityOrderID) error
}

type Service struct {
	d      Deps
	retain *retain.Retainer
}

func New(d Deps) *Service {
	return &Service{d: d, retain: retain.New(d.DB, d.Now, d.Preservation)}
}

func (s *Service) now() time.Time { return s.d.Now().UTC().Truncate(time.Microsecond) }

func pageSize(size int32) (int32, error) {
	return pagination.PageSize(size, sanction.ListDefaultPageSize, sanction.ListMaxPageSize)
}

func inquiryPageSize(size int32) (int32, error) { return pagination.PageSize(size, 50, 100) }

const ConflictTargetKey = "conflictTarget"

func invalidOn(field string, m uitext.Message) error {
	return apperr.ForUser(apperr.KindInvalidInput, m).On(field)
}
