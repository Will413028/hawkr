package membership

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	DefaultPlanCode                 = "free"
	DefaultMonthlyAnswerLimit int32 = 100
)

type Deps struct {
	DB  *db.DB
	Now func() time.Time
}

type Service struct {
	deps Deps
}

func New(deps Deps) *Service { return &Service{deps: deps} }

func Period(anchor, now time.Time) (time.Time, time.Time) {
	start := anchor.UTC()
	end := nextMonth(start)
	for !now.Before(end) {
		start = end
		end = nextMonth(start)
	}
	return start, end
}

func nextMonth(current time.Time) time.Time {
	year, month, day := current.Date()
	last := time.Date(year, month+2, 0, 0, 0, 0, 0, time.UTC).Day()
	return time.Date(year, month+1, min(day, last), current.Hour(), current.Minute(), current.Second(), current.Nanosecond(), time.UTC)
}

func (service *Service) Entitlement(ctx context.Context, buyerID ids.BuyerID) (model.Entitlement, error) {
	if err := model.Positive(buyerID); err != nil {
		return model.Entitlement{}, err
	}
	queries := store.New(service.deps.DB.Conn(ctx))
	buyerRow, err := queries.ByID(ctx, buyerID)
	if err != nil {
		return model.Entitlement{}, model.Error(ctx, err)
	}
	if buyerRow.Status == string(model.Closed) {
		return model.Entitlement{}, apperr.ForUser(apperr.KindNotFound, text.BuyerClosed(uitext.LocaleFrom(ctx)))
	}
	start, end := Period(buyerRow.CreatedAt, service.deps.Now().UTC())
	return model.Entitlement{PlanCode: DefaultPlanCode, MonthlyAnswerLimit: DefaultMonthlyAnswerLimit, PeriodStart: start, PeriodEnd: end}, nil
}
