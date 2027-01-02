//go:build integration

package seller_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestTerminationRestrictionsAgreeAcrossTheRestrictionQueries(t *testing.T) {
	t.Parallel()
	f := setup(t)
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
		want    bool
	}
	notice := 720 * time.Hour
	shapes := []shape{
		{"預告：尚未開始", "TERMINATION", "NOTICE", now.Add(-time.Hour), nil, false, false},
		{"預告：剛好開始", "TERMINATION", "NOTICE", now.Add(-notice), nil, false, true},
		{"預告：晚 1µs 才開始", "TERMINATION", "NOTICE", now.Add(-notice + us), nil, false, false},
		{"預告：早 1µs 已開始", "TERMINATION", "NOTICE", now.Add(-notice - us), nil, false, true},
		{"預告期間內關店（結束早於開始）", "TERMINATION", "NOTICE", now.Add(-time.Hour), at(-30 * time.Minute), false, false},
		{"預告期間內關店（結束剛好是 now）", "TERMINATION", "NOTICE", now.Add(-time.Hour), at(0), false, false},
		{"預告期間內關店（結束晚 now 1µs）", "TERMINATION", "NOTICE", now.Add(-time.Hour), at(us), false, false},
		{"預告：生效後關店", "TERMINATION", "NOTICE", now.Add(-notice - time.Hour), at(-time.Minute), false, false},
		{"21.3 永久", "TERMINATION", "CEASED_BUSINESS", now.Add(-5 * 24 * time.Hour), nil, false, true},
		{"21.3 剛建立", "TERMINATION", "FRAUD", now, nil, false, true},
		{"21.3 撤銷", "TERMINATION", "FRAUD", now.Add(-time.Hour), nil, true, false},
		{"預告撤銷", "TERMINATION", "NOTICE", now.Add(-time.Hour), nil, true, false},
		{"停權：晚 1µs 才開始", "SUSPENSION", "", now.Add(us), at(time.Hour), false, false},
		{"停權：剛好開始", "SUSPENSION", "", now, at(time.Hour), false, true},
	}
	measureIDs := make([]ids.MeasureID, len(shapes))
	for i, sh := range shapes {
		measureIDs[i] = ids.New[ids.MeasureID](uuid.NewV7)
		account := idfixture.Account(int64(200000 + i))
		_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO seller.stores (store_id, store_code, account_id, store_name, currency, created_at, updated_at) VALUES (uuidv7(), $1, $2, 'x', 'TWD', $3, $3)`,
			3100000000+int64(i), account, now)
		must(t, err)
		basis := "CONTRACT"
		r := Restriction{
			AccountID: account, SourceKind: RestrictionFromMeasure, SourceID: measureIDs[i].String(), Kind: RestrictionTerminated,
			StartsAt: sh.created, EndsAt: sh.ends, Basis: &basis,
		}
		if sh.ground == "NOTICE" {
			r.StartsAt = sh.created.Add(notice)
		}
		if sh.kind == "SUSPENSION" {
			r.Kind, r.AffectsIdentity = RestrictionSuspended, true
			basis = "RISK"
			risk := "FRAUD"
			r.RiskGround = &risk
		} else {
			r.TerminationGround = &sh.ground
			r.AffectsIdentity = sh.ground != "NOTICE"
		}
		if sh.revoked {
			lifted := now.Add(-time.Minute)
			r.LiftedAt = &lifted
		}
		must(t, f.module.ImposeRestriction(ctx, r))
	}
	q := store.New(f.db.Conn(ctx))
	var accounts []ids.AccountID
	for i := range shapes {
		accounts = append(accounts, idfixture.Account(int64(200000+i)))
	}
	perAccount := map[ids.MeasureID]bool{}
	byAccount, err := stint.EffectiveMany(ctx, q, accounts, now)
	must(t, err)
	for _, s := range byAccount {
		for _, id := range s.IDs() {
			perAccount[id] = true
		}
	}
	all := map[ids.MeasureID]bool{}
	rows, err := q.EffectiveRestrictionsAll(ctx, now)
	must(t, err)
	for _, r := range rows {
		all[ids.From[ids.MeasureID](r.MeasureID)] = true
	}
	for i, sh := range shapes {
		if perAccount[measureIDs[i]] != sh.want || all[measureIDs[i]] != sh.want {
			t.Errorf("%s：EffectiveRestrictions=%v EffectiveRestrictionsAll=%v want active=%v", sh.name, perAccount[measureIDs[i]], all[measureIDs[i]], sh.want)
		}
	}
}
