//go:build integration

package app

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

func TestContentMatchReviewsIncludeOverdueRowsAndExcludeClosedRows(t *testing.T) {
	t.Parallel()
	d, m := newReviewQueueFixture(t)
	ctx := context.Background()
	accountID, err := sellerfixture.NewAccount(ctx, d, reviewQueueBase)
	reviewQueueMust(t, err)
	storeID, err := sellerfixture.ExposableStoreNamed(ctx, d, accountID, reviewQueueBase, "審核佇列商店", shippingfixture.DefaultProfile(d, func() time.Time { return reviewQueueBase }))
	reviewQueueMust(t, err)
	module := moderationAt(t, d, func() time.Time { return reviewQueueBase })
	root, err := module.CreateMeasure(ctx, moderation.CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(1), StoreID: storeID, Kind: moderation.MeasureContentTakedown, Statement: "內容違規", Note: "root",
		Violation: &moderation.ViolationBasis{Finding: &moderation.NewFinding{Category: "SPAM", Severity: moderation.SeverityLow}},
		Takedown:  &moderation.ContentTakedown{Contents: []moderation.TakedownContent{{ContentRef: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}}}},
	})
	reviewQueueMust(t, err)
	confirmedRoot, err := module.CreateMeasure(ctx, moderation.CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(1), StoreID: storeID, Kind: moderation.MeasureContentTakedown, Statement: "另一則內容違規", Note: "confirmed",
		Violation: &moderation.ViolationBasis{Finding: &moderation.NewFinding{Category: "SPAM", Severity: moderation.SeverityLow}},
		Takedown:  &moderation.ContentTakedown{Contents: []moderation.TakedownContent{{ContentRef: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}}}},
	})
	reviewQueueMust(t, err)
	reviewIDs := []ids.MatchReviewID{ids.New[ids.MatchReviewID](uuid.NewV7), ids.New[ids.MatchReviewID](uuid.NewV7), ids.New[ids.MatchReviewID](uuid.NewV7), ids.New[ids.MatchReviewID](uuid.NewV7), ids.New[ids.MatchReviewID](uuid.NewV7)}
	contentIDs := []uuid.UUID{uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()}
	statuses := []string{"OPEN", "OPEN", "CONFIRMED", "RELEASED", "VOIDED"}
	now := reviewQueueBase.Add(time.Hour)
	for i, id := range reviewIDs {
		var measureID any
		var adminID, systemCause any
		var closedAt any
		if i == 0 {
			measureID = root.Measure.ID
		}
		if i == 2 {
			measureID = confirmedRoot.Measure.ID
		}
		if statuses[i] == "CONFIRMED" || statuses[i] == "RELEASED" {
			adminID, closedAt = idfixture.Admin(1), now
		}
		if statuses[i] == "VOIDED" {
			systemCause, closedAt = "CONTENT_MATCH", now
		}
		opened := reviewQueueBase
		due := reviewQueueBase.Add(24 * time.Hour)
		if i == 1 {
			opened = reviewQueueBase.Add(-48 * time.Hour)
			due = reviewQueueBase.Add(-24 * time.Hour)
		}
		_, err := d.Conn(ctx).Exec(ctx, `INSERT INTO moderation.match_reviews
(id, match_event_id, store_id, account_id, source_measure_id, content_kind, content_id, measure_id, status, version,
 opened_at, due_at, created_at, updated_at, closed_at, closed_by_admin_id, closed_by_system_cause)
VALUES ($1, $2, $3, $4, $5, 'POST', $6, $7, $8, 1, $9, $10, $9, $9, $11, $12, $13)`,
			id, uuid.NewV7(), storeID, accountID, root.Measure.ID, contentIDs[i], measureID, statuses[i], opened, due, closedAt, adminID, systemCause)
		reviewQueueMust(t, err)
	}
	items, err := m.List(ctx, now, []reviewqueue.Kind{reviewqueue.ContentMatch}, nil, 100)
	reviewQueueMust(t, err)
	if len(items) != 2 {
		t.Fatalf("open content-match queue rows=%d, want normal and overdue", len(items))
	}
	byID := map[string]reviewqueue.Item{}
	for _, item := range items {
		byID[item.ItemID] = item
	}
	for _, index := range []int{0, 1} {
		item, ok := byID[reviewIDs[index].String()]
		if !ok || item.MatchReviewID == nil || *item.MatchReviewID != reviewIDs[index] || item.StoreID == nil || *item.StoreID != storeID ||
			item.StoreName != "" || (index == 0 && (item.MeasureID == nil || *item.MeasureID != root.Measure.ID)) ||
			(index == 1 && (item.MeasureID != nil || item.Due.After(now))) {
			t.Fatalf("content-match queue item %d = %+v", index, item)
		}
	}
	for _, index := range []int{2, 3, 4} {
		for _, item := range items {
			if item.ItemID == reviewIDs[index].String() {
				t.Fatalf("closed %s review appeared in queue: %+v", statuses[index], item)
			}
		}
	}
}
