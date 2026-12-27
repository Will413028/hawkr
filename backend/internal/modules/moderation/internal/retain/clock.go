package retain

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

type CaseClock struct {
	ClosedAt        *time.Time
	AppealDeadlines []time.Time
	AppealPending   bool
	LegalHold       bool
}

func ClearableAt(c CaseClock) (time.Time, bool) {
	if c.ClosedAt == nil || c.AppealPending || c.LegalHold {
		return time.Time{}, false
	}
	start := *c.ClosedAt
	for _, deadline := range c.AppealDeadlines {
		if deadline.After(start) {
			start = deadline
		}
	}
	return retention.Until(retention.Applicable{Reason: retention.Appeal, From: start})
}

func ClearableBy(c CaseClock, now time.Time) bool {
	at, ok := ClearableAt(c)
	return ok && !now.Before(at)
}

func (r *Retainer) CaseClocks(ctx context.Context, caseIDs []uuid.UUID) (map[uuid.UUID]CaseClock, error) {
	q := store.New(r.db.Conn(ctx))
	cases, err := q.CaseClocksOf(ctx, caseIDs)
	if err != nil {
		return nil, fmt.Errorf("moderation：讀取案件的結案時間與待決申覆：%w", err)
	}
	actions, err := q.CaseAppealableActions(ctx, caseIDs)
	if err != nil {
		return nil, fmt.Errorf("moderation：讀取案件的處分與隱藏：%w", err)
	}
	out := make(map[uuid.UUID]CaseClock, len(cases))
	for _, c := range cases {
		out[c.ID] = CaseClock{ClosedAt: c.ClosedAt, AppealPending: c.AppealPending}
	}
	for _, a := range actions {
		clock := out[a.CaseID]
		clock.AppealDeadlines = append(clock.AppealDeadlines, sanction.AppealDeadline(sanction.MeasureKind(a.Kind), a.CreatedAt, a.StartsAt))
		out[a.CaseID] = clock
	}
	return out, nil
}
