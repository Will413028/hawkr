//go:build integration

package moderation

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/measure"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestTerminationShapesAgreeAcrossStateOfAndTheStateQueries(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	now := f.now
	us := time.Microsecond
	at := func(d time.Duration) *time.Time { v := now.Add(d); return &v }
	type shape struct {
		name    string
		kind    string
		ground  string
		created time.Time
		ends    *time.Time
		revoked bool
		want    MeasureState
	}
	notice := 720 * time.Hour
	shapes := []shape{
		{"預告：尚未開始", "TERMINATION", "NOTICE", now.Add(-time.Hour), nil, false, StateScheduled},
		{"預告：剛好開始", "TERMINATION", "NOTICE", now.Add(-notice), nil, false, StateActive},
		{"預告：晚 1µs 才開始", "TERMINATION", "NOTICE", now.Add(-notice + us), nil, false, StateScheduled},
		{"預告：早 1µs 已開始", "TERMINATION", "NOTICE", now.Add(-notice - us), nil, false, StateActive},
		{"預告期間內關店（結束早於開始）", "TERMINATION", "NOTICE", now.Add(-time.Hour), at(-30 * time.Minute), false, StateEnded},
		{"預告期間內關店（結束剛好是 now）", "TERMINATION", "NOTICE", now.Add(-time.Hour), at(0), false, StateEnded},
		{"預告期間內關店（結束晚 now 1µs）", "TERMINATION", "NOTICE", now.Add(-time.Hour), at(us), false, StateScheduled},
		{"預告：生效後關店", "TERMINATION", "NOTICE", now.Add(-notice - time.Hour), at(-time.Minute), false, StateEnded},
		{"21.3 永久", "TERMINATION", "CEASED_BUSINESS", now.Add(-5 * 24 * time.Hour), nil, false, StateActive},
		{"21.3 剛建立", "TERMINATION", "FRAUD", now, nil, false, StateActive},
		{"21.3 撤銷", "TERMINATION", "FRAUD", now.Add(-time.Hour), nil, true, StateRevoked},
		{"預告撤銷", "TERMINATION", "NOTICE", now.Add(-time.Hour), nil, true, StateRevoked},
		{"停權：晚 1µs 才開始", "SUSPENSION", "", now.Add(us), at(time.Hour), false, StateScheduled},
		{"停權：剛好開始", "SUSPENSION", "", now, at(time.Hour), false, StateActive},
	}
	measureIDs := make([]ids.MeasureID, len(shapes))
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		c := f.db.Conn(ctx)
		for i, sh := range shapes {
			measureIDs[i] = ids.New[ids.MeasureID](uuid.NewV7)
			account := idfixture.Account(int64(200000 + i))
			var storeID ids.StoreID
			if err := c.QueryRow(ctx, `INSERT INTO seller.stores (store_id, store_code, account_id, store_name, currency, created_at, updated_at) VALUES (uuidv7(), $1, $2, 'x', 'TWD', $3, $3) RETURNING store_id`,
				3100000000+int64(i), account, now).Scan(&storeID); err != nil {
				return err
			}
			starts := sh.created
			if sh.ground == "NOTICE" {
				starts = sh.created.Add(notice)
			}
			status, reason, by, revokedAt := "ENFORCED", any(nil), any(nil), any(nil)
			if sh.revoked {
				status, reason, by, revokedAt = "REVOKED", "OTHER", idfixture.Admin(1), now.Add(-time.Minute)
			}
			basis, risk, review := "CONTRACT", any(nil), any(nil)
			if sh.kind == "SUSPENSION" {
				basis, risk, review = "RISK", "FRAUD", sh.created.Add(24*time.Hour)
			}
			if _, err := c.Exec(ctx, `INSERT INTO moderation.measures (id, account_id, store_id, kind, basis, risk_ground, review_by, termination_ground, statement, ends_at, status,
					current_revision, created_by_admin_id, created_at, updated_at, starts_at, revoked_reason, revoked_by_admin_id, revoked_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), 'x', $9, $10, 1, '00000000-0000-7000-8000-000000000001', $11, $11, $12, $13, $14, $15)`,
				measureIDs[i], account, storeID, sh.kind, basis, risk, review, sh.ground, sh.ends, status, sh.created, starts, reason, by, revokedAt); err != nil {
				return err
			}
			if _, err := c.Exec(ctx, `INSERT INTO moderation.measure_revisions (measure_id, revision, statement, ends_at, admin_id, created_at) VALUES ($1, 1, 'x', $2, '00000000-0000-7000-8000-000000000001', $3)`,
				measureIDs[i], sh.ends, sh.created); err != nil {
				return err
			}
			if err := f.writeRestriction(ctx, measureIDs[i]); err != nil {
				return err
			}
		}
		return nil
	}))
	q := store.New(f.db.Conn(ctx))
	effective, err := f.seller.EffectiveSanctions(ctx, now)
	must(t, err)
	restricted := map[ids.MeasureID]bool{}
	for _, sanctions := range effective {
		for _, id := range sanctions.IDs() {
			restricted[id] = true
		}
	}
	scheduledIDs, err := measure.ScheduledMeasureIDs(ctx, q, idfixture.Account(0), now)
	must(t, err)
	scheduled := map[ids.MeasureID]bool{}
	for _, id := range scheduledIDs {
		scheduled[id] = true
	}
	for i, sh := range shapes {
		var row store.ModerationMeasure
		stored, err := q.MeasureByID(ctx, measureIDs[i])
		must(t, err)
		row = stored
		got := sanction.StateOf(MeasureStatus(row.Status), MeasureKind(row.Kind), row.StartsAt, row.EndsAt, now)
		if got != sh.want {
			t.Errorf("%s：StateOf=%s want=%s", sh.name, got, sh.want)
		}
		wantActive, wantScheduled := sh.want == StateActive, sh.want == StateScheduled
		if restricted[measureIDs[i]] != wantActive {
			t.Errorf("%s：EffectiveSanctions=%v want active=%v", sh.name, restricted[measureIDs[i]], wantActive)
		}
		if scheduled[measureIDs[i]] != wantScheduled {
			t.Errorf("%s：ScheduledMeasureIDs=%v want=%v", sh.name, scheduled[measureIDs[i]], wantScheduled)
		}
	}
	state := StateEnded
	page, err := f.module.AdminMeasures(ctx, AdminMeasureListInput{State: &state, PageSize: 100})
	must(t, err)
	endedWant := map[ids.MeasureID]bool{}
	for i, sh := range shapes {
		if sh.want == StateEnded {
			endedWant[measureIDs[i]] = true
		}
	}
	endedGot := map[ids.MeasureID]bool{}
	for _, m := range page.Items {
		endedGot[m.ID] = true
	}
	if len(endedGot) != len(endedWant) {
		t.Errorf("ENDED 清單=%d 筆，預期 %d", len(endedGot), len(endedWant))
	}
	for id := range endedWant {
		if !endedGot[id] {
			t.Errorf("ENDED 清單缺 %s", id)
		}
	}
	f.assertCurrentValuesMatchHistory(t)
}
