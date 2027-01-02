package retain

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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

func (r *Retainer) CaseClocks(ctx context.Context, caseIDs []ids.CaseID) (map[ids.CaseID]CaseClock, error) {
	q := store.New(r.db.Conn(ctx))
	cases, err := q.CaseClocksOf(ctx, ids.UUIDs(caseIDs))
	if err != nil {
		return nil, fmt.Errorf("moderation：讀取案件的結案時間與待決申覆：%w", err)
	}
	actions, err := q.CaseAppealableActions(ctx, ids.UUIDs(caseIDs))
	if err != nil {
		return nil, fmt.Errorf("moderation：讀取案件的處分：%w", err)
	}
	underAppeal, err := casesWithMeasureAppeal(ctx, q, caseIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[ids.CaseID]CaseClock, len(cases))
	for _, c := range cases {
		out[c.ID] = CaseClock{ClosedAt: c.ClosedAt, AppealPending: underAppeal[c.ID]}
	}
	for _, a := range actions {
		clock := out[a.CaseID]
		clock.AppealDeadlines = append(clock.AppealDeadlines, sanction.AppealDeadline(sanction.MeasureKind(a.Kind), a.CreatedAt, a.StartsAt))
		out[a.CaseID] = clock
	}
	return out, nil
}

func casesWithMeasureAppeal(ctx context.Context, q *store.Queries, caseIDs []ids.CaseID) (map[ids.CaseID]bool, error) {
	out := map[ids.CaseID]bool{}
	if len(caseIDs) == 0 {
		return out, nil
	}
	links, err := q.AppealCaseLinks(ctx, store.AppealCaseLinksParams{CaseIds: ids.UUIDs(caseIDs)})
	if err != nil {
		return nil, fmt.Errorf("moderation：讀取案件受哪些處分的申覆影響：%w", err)
	}
	measureIDs := make([]ids.MeasureID, len(links))
	for i, link := range links {
		measureIDs[i] = link.MeasureID
	}
	pending, err := q.MeasuresWithPendingAppeal(ctx, ids.UUIDs(measureIDs))
	if err != nil {
		return nil, fmt.Errorf("moderation：讀取待決申覆的處分：%w", err)
	}
	for _, link := range links {
		if slices.Contains(pending, link.MeasureID.UUID()) {
			out[link.CaseID] = true
		}
	}
	return out, nil
}

func (r *Retainer) CasesAffectedByAppealOf(ctx context.Context, measureIDs []ids.MeasureID) ([]ids.CaseID, error) {
	if len(measureIDs) == 0 {
		return nil, nil
	}
	links, err := store.New(r.db.Conn(ctx)).AppealCaseLinks(ctx, store.AppealCaseLinksParams{MeasureIds: ids.UUIDs(measureIDs)})
	if err != nil {
		return nil, fmt.Errorf("moderation：讀取處分申覆影響的案件：%w", err)
	}
	var out []ids.CaseID
	for _, link := range links {
		if !slices.Contains(out, link.CaseID) {
			out = append(out, link.CaseID)
		}
	}
	return out, nil
}
