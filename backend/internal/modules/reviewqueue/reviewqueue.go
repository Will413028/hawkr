package reviewqueue

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue/internal/items"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type Deps struct {
	DB *db.DB
}

type Module struct {
	items *items.Service
}

func New(d Deps) *Module {
	if d.DB == nil {
		panic("reviewqueue: missing dependency")
	}
	return &Module{items: items.New(items.Deps{DB: d.DB})}
}

type (
	Kind   = model.Kind
	Item   = model.Item
	Cursor = model.Cursor
)

const (
	ReportTriage               = model.ReportTriage
	CaseDecision               = model.CaseDecision
	CaseInquiryOverdue         = model.CaseInquiryOverdue
	AuthorityOrder             = model.AuthorityOrder
	AuthorityTargetNotice      = model.AuthorityTargetNotice
	MeasureAppeal              = model.MeasureAppeal
	MeasureLiftRequest         = model.MeasureLiftRequest
	MeasureReview              = model.MeasureReview
	KYCApplication             = model.KYCApplication
	PaymentAccountCreateFailed = model.PaymentAccountCreateFailed
	PaymentAccountPurgeStuck   = model.PaymentAccountPurgeStuck
	PaymentRefundNeedsAction   = model.PaymentRefundNeedsAction
	PaymentRefundDuplicate     = model.PaymentRefundDuplicate
	SharedBankAccount          = model.SharedBankAccount
	ModerationCase             = model.ModerationCase
	ContentMatch               = model.ContentMatch

	PaymentDisputeNeedsAssignment = model.PaymentDisputeNeedsAssignment
	PaymentDisputeDebitUnreadable = model.PaymentDisputeDebitUnreadable
	PaymentEarningsMismatch       = model.PaymentEarningsMismatch
)

func Kinds() []Kind { return append([]Kind(nil), model.Kinds...) }

func CursorOf(item Item) Cursor { return model.CursorOf(item) }

func (m *Module) List(ctx context.Context, now time.Time, kinds []Kind, after *Cursor, limit int32) ([]Item, error) {
	return m.items.List(ctx, now, kinds, after, limit)
}
