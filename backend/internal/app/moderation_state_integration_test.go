//go:build integration

package app

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

func TestSecondProductTakedownIsRejectedAndTheFirstStillHides(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	ctx := context.Background()
	storeID, accountID := f.store()
	p := f.product(storeID, accountID, catalog.StatusActive, 5)
	measure := f.takedown(storeID, p.ID)
	err := f.d.InTx(ctx, func(ctx context.Context) error {
		_, err := f.catalog.ApplyTakedown(ctx, contentaction.Takedown{
			MeasureID: ids.New[ids.MeasureID](uuid.NewV7), StoreID: storeID, AccountID: accountID, OccurredAt: f.now,
			Contents: []contentkind.ContentRef{{Kind: contentkind.Product, ID: p.ID.UUID()}}, EvidenceSnapshots: make(map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef),
		})
		return err
	})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Reason != apperr.ReasonContentTakedownActive {
		t.Fatalf("同一商品的第二個下架要回 CONTENT_TAKEDOWN_ACTIVE：%v", err)
	}
	f.expectBuyerVisibility(p, false, "第二個下架被拒後")
	f.revoke(measure)
	f.expectBuyerVisibility(p, true, "撤銷後")
}

func TestRetiringTwoStoresWithPendingPostsAndProductsKeepsLockOrder(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d, checker := pg.NewDBWithChecker(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	bus := events.NewBus()
	now := time.Now().UTC()
	clock := func() time.Time { return now }
	m := assembly.New(clockedResources(t, d, bus, clock))
	serve := newTestServe(t, m, fakeModel())
	subscribeAppEvents(m, serve.Moderation.Retention(), serve.Moderation.Sanctions())
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Conn(ctx).Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	var leaf uuid.UUID
	if err := d.Pool().QueryRow(ctx, `SELECT id FROM catalog.categories WHERE parent_id IS NOT NULL ORDER BY id LIMIT 1`).Scan(&leaf); err != nil {
		t.Fatal(err)
	}
	closedAt := now.AddDate(-20, 0, 0)
	for i := range 2 {
		account := lifecycleAccount(t, ctx, m.Identity, "retire-pending-"+string(rune('a'+i)))
		storeID, err := sellerfixture.ExposableStoreNamed(ctx, d, account, now, "退場測試店"+string(rune('甲'+i)), shippingfixture.DefaultProfile(d, clock))
		if err != nil {
			t.Fatal(err)
		}
		productID, postID := uuid.NewV7(), uuid.NewV7()
		exec(`INSERT INTO catalog.products (id, store_id, category_id, title, status, first_published_at, min_price, max_price, currency, created_at, updated_at)
			VALUES ($1, $2, $3, 'p', 'ACTIVE', $4, 100, 100, 'TWD', $4, $4)`, productID, storeID, leaf, now)
		exec(`INSERT INTO social.posts (id, store_id, body, status, published_at, created_at, updated_at)
			VALUES ($1, $2, 'p', 'PUBLISHED', $3, $3, $3)`, postID, storeID, now)
		source, err := moderationOf(m).CreateMeasure(ctx, moderation.CreateMeasureInput{Action: "test",
			AdminID: idfixture.Admin(7), StoreID: storeID, Kind: moderation.MeasureWarning, Statement: "警告", Note: "測試",
			Violation: &moderation.ViolationBasis{Finding: &moderation.NewFinding{Category: policy.Fraud, Severity: moderation.SeverityLow}},
		})
		if err != nil {
			t.Fatal(err)
		}
		for kind, contentID := range map[contentkind.Kind]uuid.UUID{contentkind.Product: productID, contentkind.Post: postID} {
			reviewID := uuid.NewV7()
			exec(`INSERT INTO moderation.match_reviews (id, match_event_id, store_id, account_id, source_measure_id, content_kind, content_id, opened_at, due_at, created_at, updated_at)
				VALUES ($1, uuidv7(), $2, $3, $4, $5, $6, $7::timestamptz, $7::timestamptz + interval '2 days', $7::timestamptz, $7::timestamptz)`,
				reviewID, storeID, account, source.Measure.ID, string(kind), contentID, now)
			pending := `INSERT INTO catalog.match_holds (product_id, created_at) VALUES ($1, now())`
			if kind == contentkind.Post {
				pending = `INSERT INTO social.match_holds (post_id, created_at) VALUES ($1, now())`
			}
			exec(pending, contentID)
		}
		exec(`WITH closure AS (INSERT INTO seller.store_closures (store_id, closed_at) VALUES ($1, $2)),
			reason AS (INSERT INTO seller.store_closure_reasons (store_id, closed_at, kind, source_id, requested_at, cancel_unshipped_orders) VALUES ($1, $2, 'ACCOUNT_OWNER', '00000000-0000-0000-0000-000000000000', $2, false))
			UPDATE seller.stores SET status = 'CLOSED', current_closed_at = $2 WHERE store_id = $1`, storeID, closedAt)
	}
	count := func(from string) int {
		t.Helper()
		var n int
		if err := d.Pool().QueryRow(ctx, "SELECT count(*) FROM "+from).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count("catalog.match_holds") != 2 || count("social.match_holds") != 2 {
		t.Fatal("兩家各要有一件扣住的商品與一篇扣住的貼文")
	}

	if _, err := m.Seller.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count("seller.stores WHERE retired_at IS NOT NULL"); n != 2 {
		t.Fatalf("退場的店 = %d，預期 2", n)
	}
	if n := count("moderation.match_reviews WHERE status = 'VOIDED'"); n != 4 {
		t.Fatalf("作廢的待審 = %d，預期 4", n)
	}
	if n := count("catalog.match_holds") + count("social.match_holds"); n != 0 {
		t.Fatalf("退場後擁有者仍有 %d 列扣住", n)
	}
	if errs := checker.Errors(); len(errs) != 0 {
		t.Fatalf("lockorder checker 無法分析 SQL：%v", errs)
	}
	if violations := checker.Violations(); len(violations) != 0 {
		t.Fatalf("退場發生鎖順序倒退：%v", violations)
	}
}
