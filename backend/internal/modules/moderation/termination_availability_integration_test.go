//go:build integration

package moderation

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func TestTerminationAvailabilityIsTheSameRuleAsCreateMeasure(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	var every, withoutNotice []seller.TerminationGround
	for _, g := range TerminationGroundValues() {
		if g != seller.GroundLinkedAccount {
			every = append(every, g)
		}
		if g != seller.GroundLinkedAccount && g != seller.GroundNotice {
			withoutNotice = append(withoutNotice, g)
		}
	}
	finding := func(storeID ids.StoreID) uuid.UUID {
		warn := f.violate(t, storeID, SeverityLow, MeasureWarning, nil)
		return warn.Findings[0].ID
	}
	type scene struct {
		name    string
		storeID ids.StoreID
		want    []seller.TerminationGround
		cited   uuid.UUID
	}
	var scenes []scene

	_, open := f.open(t)
	scenes = append(scenes, scene{"開著的店", open.StoreID, every, finding(open.StoreID)})

	_, suspended := f.open(t)
	cited := finding(suspended.StoreID)
	f.suspend(t, suspended.StoreID)
	scenes = append(scenes, scene{"開著而且停權中的店", suspended.StoreID, every, cited})

	ownerAccount, owner := f.open(t)
	cited = finding(owner.StoreID)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, ownerAccount)
	must(t, err)
	scenes = append(scenes, scene{"賣家自己關閉、帳號最近的店", owner.StoreID, withoutNotice, cited})

	_, closed := f.open(t)
	cited = finding(closed.StoreID)
	f.effect(t, f.terminate(t, closed.StoreID, seller.GroundFraud))
	scenes = append(scenes, scene{"終止合作關閉、帳號最近的店", closed.StoreID, withoutNotice, cited})

	oldAccount, oldStore := f.open(t)
	cited = finding(oldStore.StoreID)
	_, err = sellerfixture.Close(ctx, f.db, f.seller, oldAccount)
	must(t, err)
	newer, err := f.seller.Apply(ctx, validApply(oldAccount))
	must(t, err)
	scenes = append(scenes, scene{"已關閉、帳號有較新的店", oldStore.StoreID, nil, cited}, scene{"帳號較新的店（開著）", newer.StoreID, every, cited})

	f.now = f.now.Add(8 * 24 * time.Hour)
	for _, sc := range scenes {
		t.Run(sc.name, func(t *testing.T) {
			state, err := f.module.StoreWithActiveMeasures(ctx, sc.storeID)
			must(t, err)
			if got := terminationGrounds(state); !slices.Equal(got, sc.want) {
				t.Fatalf("可建立的事由 = %v，期望 %v", got, sc.want)
			}
			for _, g := range every {
				state, err := f.module.StoreWithActiveMeasures(ctx, sc.storeID)
				must(t, err)
				grounds := terminationGrounds(state)
				offered := slices.Contains(grounds, g)
				created, createErr := f.createTermination(sc.storeID, g, func(in *CreateMeasureInput) {
					if g == seller.GroundMaterialBreach {
						in.Termination.Violation = &ViolationBasis{CitedFindingIDs: []uuid.UUID{sc.cited}}
					}
				})
				if createErr == nil {
					i := slices.Index(grounds, g)
					if i < 0 {
						t.Fatalf("事由 %s：CreateMeasure 成功但清單沒有它：%+v", g, state.Terminations)
					}
					effective := f.now.UTC().Truncate(time.Microsecond)
					if at := state.Terminations[i].EffectiveAt; at != nil {
						effective = *at
					}
					if !created.Measure.StartsAt.Equal(effective) {
						t.Errorf("事由 %s：清單給的生效時間 %v，CreateMeasure 排的 %v", g, effective, created.Measure.StartsAt)
					}
					if (g == seller.GroundNotice) != (state.Terminations[i].EffectiveAt != nil) {
						t.Errorf("事由 %s：只有預告終止是排程生效", g)
					}
				}
				if offered != (createErr == nil) {
					t.Errorf("事由 %s：清單說 %v，CreateMeasure 回 %v", g, offered, createErr)
				}
				if !offered && (apperr.KindOf(createErr) != apperr.KindFailedPrecondition || !strings.Contains(errsentence.Of(createErr), "店家已關閉")) {
					t.Errorf("事由 %s 不可用時要回 failed_precondition，句子說店家已關閉：%v", g, createErr)
				}
			}
		})
	}
}

func TestLinkedTerminationAvailabilityIsTheSameRuleAsCreateMeasure(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	accountA, sA, _ := f.submittedCompany(t, taxIDOne)
	accountB, sB, _ := f.submittedCompany(t, taxIDOne)

	parity := func(label string, source Measure, wantAny map[ids.AccountID]bool) {
		t.Helper()
		for _, l := range f.measureOf(t, source.ID).LinkedAccounts {
			want, listed := wantAny[l.AccountID]
			if !listed {
				t.Fatalf("%s：多出帳號 %s", label, l.AccountID)
			}
			if l.CanCreateLinkedTermination != want {
				t.Errorf("%s：帳號 %s can_create_linked_termination = %v，期望 %v", label, l.AccountID, l.CanCreateLinkedTermination, want)
			}
			if (l.TerminationEffect != nil) != l.CanCreateLinkedTermination || (l.TerminationEffect != nil && l.TerminationEffect.EffectiveAt != nil) {
				t.Errorf("%s：帳號 %s 可建立時要有立即生效的效果，不可建立時沒有：%+v", label, l.AccountID, l.TerminationEffect)
			}
			src := source.ID
			_, err := f.createTermination(l.StoreID, seller.GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &src })
			if l.CanCreateLinkedTermination != (err == nil) {
				t.Errorf("%s：帳號 %s 清單說 %v，CreateMeasure 回 %v", label, l.AccountID, l.CanCreateLinkedTermination, err)
			}
			if err == nil {
				created := f.measureOf(t, source.ID).LinkedAccounts
				for _, c := range created {
					if c.AccountID == l.AccountID && c.LinkedMeasureID != nil {
						f.revoke(t, f.measureOf(t, *c.LinkedMeasureID))
					}
				}
			}
		}
	}

	suspension := f.suspend(t, sA.StoreID)
	if got := f.measureOf(t, suspension.ID).LinkedAccounts; len(got) != 1 || got[0].AccountID != accountB {
		t.Fatalf("停權來源要列出帳號 B：%+v", got)
	}
	parity("停權來源", suspension, map[ids.AccountID]bool{accountB: false})
	endRisk := f.endRisk(t, suspension)
	_ = endRisk

	source := f.terminate(t, sA.StoreID, seller.GroundFraud)
	parity("21.3 來源", source, map[ids.AccountID]bool{accountB: true})
	src := source.ID
	lm, err := f.createTermination(sB.StoreID, seller.GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &src })
	must(t, err)
	got := f.measureOf(t, source.ID).LinkedAccounts
	if len(got) != 1 || got[0].LinkedMeasureID == nil || got[0].CanCreateLinkedTermination {
		t.Fatalf("已建立關聯終止的列要是 false：%+v", got)
	}
	if _, err := f.createTermination(sB.StoreID, seller.GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &src }); apperr.KindOf(err) != apperr.KindAlreadyExists {
		t.Fatalf("同來源第二筆：%v", err)
	}

	parity("關聯終止當來源", f.measureOf(t, lm.Measure.ID), map[ids.AccountID]bool{accountA: false})

	f.revoke(t, f.measureOf(t, lm.Measure.ID))
	got = f.measureOf(t, source.ID).LinkedAccounts
	if len(got) != 1 || got[0].LinkedMeasureID != nil || !got[0].CanCreateLinkedTermination {
		t.Fatalf("關聯終止撤銷之後回到可建立：%+v", got)
	}

	_, err = sellerfixture.Close(ctx, f.db, f.seller, accountB)
	must(t, err)
	parity("目標店家已關閉", source, map[ids.AccountID]bool{accountB: true})
}

func TestApplyStoreSeparatesSuspensionFromTermination(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	check := func(label string, err error, want apperr.Reason, text string) {
		t.Helper()
		var ae *apperr.Error
		if apperr.KindOf(err) != apperr.KindFailedPrecondition || !errors.As(err, &ae) || ae.Reason != want || ae.DeveloperMessage() != text {
			t.Fatalf("%s：err=%v", label, err)
		}
	}
	const suspendedText = "account is suspended"
	const terminatedText = "account has an effective termination"

	suspendedAccount, s := f.open(t)
	f.suspend(t, s.StoreID)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, suspendedAccount)
	must(t, err)
	_, err = f.seller.Apply(ctx, validApply(suspendedAccount))
	check("停權", err, apperr.ReasonStoreOpeningSuspended, suspendedText)

	terminatedAccount, ts, m := f.terminated(t, seller.GroundCeasedBusiness)
	_ = ts
	_, err = f.seller.Apply(ctx, validApply(terminatedAccount))
	check("終止", err, apperr.ReasonStoreOpeningTerminated, terminatedText)

	both, bs := f.open(t)
	f.suspend(t, bs.StoreID)
	f.effect(t, f.terminate(t, bs.StoreID, seller.GroundFraud))
	_, err = f.seller.Apply(ctx, validApply(both))
	check("終止加停權", err, apperr.ReasonStoreOpeningTerminated, terminatedText)

	f.revoke(t, m)
	_, err = f.seller.Apply(ctx, validApply(terminatedAccount))
	if apperr.KindOf(err) != apperr.KindAlreadyExists {
		t.Fatalf("恢復之後：%v", err)
	}

	blockedAccount, blockedStore, _ := f.submittedCompany(t, taxIDOne)
	f.effect(t, f.terminate(t, blockedStore.StoreID, seller.GroundFraud))
	_ = blockedAccount
	other, _ := f.open(t)
	draft := f.savedDraft(t, companyDraft(other, taxIDOne))
	_, err = f.seller.SubmitKYC(ctx, seller.SubmitKYCInput{AcceptedAgreements: seller.CurrentKYCAcceptances(), AccountID: other, ExpectedVersion: draft.Version})
	var ae *apperr.Error
	if apperr.KindOf(err) != apperr.KindFailedPrecondition || !errors.As(err, &ae) || ae.Reason != (apperr.Reason{}) || errsentence.Of(ae) != uitext.CatalogMessage("seller.kyc.identity_not_eligible", uitext.ZhTW, "無法通過認證，請聯絡客服").String() {
		t.Fatalf("身分比對要維持通用錯誤：%v", err)
	}
}

func TestTwoTerminationsKeepTheStoreClosedUntilTheLastOneIsRevoked(t *testing.T) {
	t.Parallel()
	for _, order := range []string{"closing-first", "later-first"} {
		t.Run(order, func(t *testing.T) {
			f := setupSanctions(t)
			reopened := record[seller.StoreReopened](f)
			_, s, closing := f.terminated(t, seller.GroundFraud)
			f.now = f.now.Add(10 * 24 * time.Hour)
			second := f.terminate(t, s.StoreID, seller.GroundCeasedBusiness)
			first, last := closing, second
			if order == "later-first" {
				first, last = second, closing
			}
			f.now = f.now.Add(10 * 24 * time.Hour)
			f.revoke(t, first)
			if got := f.storeRow(t, s.StoreID); got.Status != seller.Closed || got.Closure == nil || len(reopened.all()) != 0 || f.storeClosures(t, s.StoreID) != 0 {
				t.Fatalf("另一筆終止仍生效，店家要維持關閉：%+v reopened=%d", got, len(reopened.all()))
			}
			if !f.isSuspended(t, s.StoreID) {
				t.Fatal("另一筆終止仍生效，帳號仍停權")
			}
			f.revoke(t, last)
			back := f.storeRow(t, s.StoreID)
			if back.Status != seller.Active || back.Closure != nil || len(reopened.all()) != 1 || f.storeClosures(t, s.StoreID) != 1 {
				t.Fatalf("最後一筆撤銷要恢復：%+v reopened=%d", back, len(reopened.all()))
			}
			var closedMeasures string
			must(t, f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT string_agg(r.source_id::text, ',') FROM seller.store_closure_reasons r JOIN seller.store_closures c USING (store_id, closed_at) WHERE r.kind = 'TERMINATION' AND c.store_id=$1 AND c.reopened_at IS NOT NULL", s.StoreID).Scan(&closedMeasures))
			if closedMeasures != closing.ID.String() {
				t.Fatalf("關店歷史要記當初關店的那一筆：%s，期望 %s", closedMeasures, closing.ID)
			}
			if f.isSuspended(t, s.StoreID) {
				t.Fatal("全部撤銷之後帳號恢復")
			}
		})
	}
}

func TestCascadeRevocationReopensOnlyAccountsWithNoOtherEffectiveTermination(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	reopened := record[seller.StoreReopened](f)
	_, sA, _ := f.submittedCompany(t, taxIDOne)
	_, sB, _ := f.submittedCompany(t, taxIDOne)
	_, sC, _ := f.submittedCompany(t, taxIDOne)
	source := f.terminate(t, sA.StoreID, seller.GroundFraud)
	f.effect(t, source)
	src := source.ID
	for _, target := range []seller.Store{sB, sC} {
		lm, err := f.createTermination(target.StoreID, seller.GroundLinkedAccount, func(in *CreateMeasureInput) { in.Termination.SourceMeasureID = &src })
		must(t, err)
		f.effect(t, lm.Measure)
	}
	independent := f.terminate(t, sC.StoreID, seller.GroundCeasedBusiness)
	for _, s := range []seller.Store{sA, sB, sC} {
		if f.storeRow(t, s.StoreID).Status != seller.Closed {
			t.Fatalf("店 %s 應該已關閉", s.StoreID)
		}
	}
	f.now = f.now.Add(5 * 24 * time.Hour)
	f.revoke(t, f.measureOf(t, source.ID))
	for _, tc := range []struct {
		store seller.Store
		want  seller.Status
	}{{sA, seller.Active}, {sB, seller.Active}, {sC, seller.Closed}} {
		if got := f.storeRow(t, tc.store.StoreID).Status; got != tc.want {
			t.Fatalf("店 %s 狀態 %s，期望 %s", tc.store.StoreID, got, tc.want)
		}
	}
	if len(reopened.all()) != 2 {
		t.Fatalf("reopened=%d", len(reopened.all()))
	}
	f.revoke(t, f.measureOf(t, independent.ID))
	if f.storeRow(t, sC.StoreID).Status != seller.Active || len(reopened.all()) != 3 {
		t.Fatalf("帳號 C 的獨立終止撤銷後恢復：%s reopened=%d", f.storeRow(t, sC.StoreID).Status, len(reopened.all()))
	}
}

func TestRetentionFollowsTheLatestAppealDeadlineAmongAllTerminations(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	purge := func() int {
		n, err := f.seller.PurgePII(context.Background())
		must(t, err)
		return n
	}
	accountID, s, closing := f.terminated(t, seller.GroundFraud)
	firstDeadline := closing.StartsAt.Add(4416 * time.Hour)
	f.now = closing.StartsAt.Add(50 * 24 * time.Hour)
	second := f.terminate(t, s.StoreID, seller.GroundCeasedBusiness)
	secondDeadline := second.StartsAt.Add(4416 * time.Hour)
	if !secondDeadline.After(firstDeadline) {
		t.Fatalf("第二筆的申覆期限要比較晚：%s %s", secondDeadline, firstDeadline)
	}

	f.now = firstDeadline.Add(time.Microsecond)
	if purge() != 0 || f.purged(t, s.StoreID) {
		t.Fatal("關店那筆的申覆期限已過，但帳號上還有申覆期限更晚的終止：不清")
	}
	f.now = secondDeadline.Add(-time.Microsecond)
	if purge() != 0 {
		t.Fatal("最晚的申覆期限之前不清")
	}

	f.now = secondDeadline.Add(-time.Hour)
	f.appeal(t, accountID, f.measureOf(t, second.ID), "我不同意")
	f.now = secondDeadline.Add(time.Hour)
	if purge() != 0 || f.purged(t, s.StoreID) {
		t.Fatal("非關店那筆的申訴待處理：legal hold 暫停清理")
	}
	cur := f.measureOf(t, second.ID)
	_, err := decideMeasureAppeal(context.Background(), f.module, second.ID, DecideAppealInput{Action: "test", AdminID: idfixture.Admin(9), ExpectedVersion: cur.Version, Outcome: RequestRejected, Reason: "維持"})
	must(t, err)
	if purge() != 1 || !f.purged(t, s.StoreID) {
		t.Fatal("裁定之後、最晚的申覆期限已過：清理")
	}

	g := setupSanctions(t)
	purgeG := func() int {
		n, err := g.seller.PurgePII(context.Background())
		must(t, err)
		return n
	}
	_, s2, closing2 := g.terminated(t, seller.GroundFraud)
	g.now = closing2.StartsAt.Add(50 * 24 * time.Hour)
	extra := g.terminate(t, s2.StoreID, seller.GroundCeasedBusiness)
	g.revoke(t, extra)
	g.now = closing2.StartsAt.Add(4416 * time.Hour).Add(time.Microsecond)
	if purgeG() != 1 || !g.purged(t, s2.StoreID) {
		t.Fatal("第二筆已撤銷：保留期回到關店那筆的申覆期限")
	}
}

func TestScheduledNoticeDoesNotKeepTheStoreClosedAfterTheOtherTerminationIsRevoked(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	_, s := f.open(t)
	notice := f.terminate(t, s.StoreID, seller.GroundNotice)
	if notice.State != StateScheduled {
		t.Fatalf("預告建立後是預定生效：%s", notice.State)
	}
	f.now = f.now.Add(time.Hour)
	fraud := f.terminate(t, s.StoreID, seller.GroundFraud)
	f.effect(t, fraud)
	if f.storeRow(t, s.StoreID).Status != seller.Closed {
		t.Fatal("終止關店")
	}
	if got := f.measureOf(t, notice.ID).State; got != StateEnded {
		t.Fatalf("關店時排著的預告隨之結束：%s", got)
	}
	f.revoke(t, fraud)
	if got := f.storeRow(t, s.StoreID); got.Status != seller.Active || got.Closure != nil {
		t.Fatalf("撤銷關店那一筆之後恢復：%+v", got)
	}
}

func TestRevokingATerminationThatDidNotCloseTheStoreNeverReopensIt(t *testing.T) {
	t.Parallel()
	for _, order := range []string{"later-first", "closing-first"} {
		t.Run(order, func(t *testing.T) {
			f := setupSanctions(t)
			reopened := record[seller.StoreReopened](f)
			_, s := f.open(t)
			notice := f.terminate(t, s.StoreID, seller.GroundNotice)
			f.now = notice.StartsAt.Add(time.Hour)
			f.effect(t, notice)
			closed := f.storeRow(t, s.StoreID)
			if closed.Status != seller.Closed || closed.Closure == nil || !slices.Contains(closed.Closure.TerminationMeasureIDs, notice.ID) {
				t.Fatalf("預告終止生效後關店，關店的措施是預告：%+v", closed.Closure)
			}
			f.now = f.now.Add(24 * time.Hour)
			later := f.terminate(t, s.StoreID, seller.GroundCeasedBusiness)
			first, last := later, notice
			if order == "closing-first" {
				first, last = notice, later
			}
			f.now = f.now.Add(24 * time.Hour)
			f.revoke(t, first)
			if got := f.storeRow(t, s.StoreID); got.Status != seller.Closed || got.Closure == nil || len(reopened.all()) != 0 {
				t.Fatalf("第一筆撤銷後店家仍因預告終止而關閉：%+v reopened=%d", got, len(reopened.all()))
			}
			f.revoke(t, last)
			if got := f.storeRow(t, s.StoreID); got.Status != seller.Active || got.Closure != nil || len(reopened.all()) != 1 {
				t.Fatalf("兩筆都撤銷後恢復：%+v reopened=%d", got, len(reopened.all()))
			}
			if f.storeClosures(t, s.StoreID) != 1 {
				t.Fatalf("關店歷史有一筆")
			}
		})
	}
}

func TestARevokedLaterTerminationDoesNotExtendTheRetention(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	purge := func() int {
		n, err := f.seller.PurgePII(context.Background())
		must(t, err)
		return n
	}
	_, s := f.open(t)
	closing := f.terminate(t, s.StoreID, seller.GroundCeasedBusiness)
	f.effect(t, closing)
	if got := f.storeRow(t, s.StoreID); got.Status != seller.Closed || got.Closure == nil || !slices.Contains(got.Closure.TerminationMeasureIDs, closing.ID) {
		t.Fatalf("關店的是第一筆：%+v", got.Closure)
	}
	f.now = f.now.Add(10 * 24 * time.Hour)
	later := f.terminate(t, s.StoreID, seller.GroundFraud)
	closingDeadline := closing.StartsAt.Add(4416 * time.Hour)
	if !later.StartsAt.Add(4416 * time.Hour).After(closingDeadline) {
		t.Fatal("關店之後才生效的那一筆，申覆期限要比較晚")
	}
	f.now = closingDeadline.Add(time.Microsecond)
	if purge() != 0 || f.purged(t, s.StoreID) {
		t.Fatal("另一筆終止未撤銷：保留到最晚的申覆期限")
	}
	f.now = closingDeadline.Add(-time.Hour)
	f.revoke(t, later)
	if got := f.storeRow(t, s.StoreID); got.Status != seller.Closed {
		t.Fatalf("造成關店的終止仍生效，店家仍關閉：%s", got.Status)
	}
	f.now = closingDeadline.Add(time.Microsecond)
	if purge() != 1 || !f.purged(t, s.StoreID) {
		t.Fatal("另一筆已撤銷：保留期只看未撤銷的終止，這個時間點可以清理")
	}
}

func TestTerminationOfADeletingAccountSuspendsItAndLeavesTheClosingToTheDeletion(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	suspended := record[seller.StoreSuspended](f)
	closed := record[seller.StoreClosed](f)
	_, s := f.open(t)
	notice := f.terminate(t, s.StoreID, seller.GroundNotice)
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.seller.BeginDeletion(ctx, s.StoreID) }))
	f.now = notice.StartsAt.Add(time.Hour)
	f.enterClosing(t, notice)
	if len(suspended.all()) != 1 || len(closed.all()) != 0 {
		t.Fatalf("停權要生效、店家不由終止關閉：suspended=%d closed=%d", len(suspended.all()), len(closed.all()))
	}
	if got := f.storeRow(t, s.StoreID); got.Status != seller.Closing {
		t.Fatalf("店家維持等待刪除：%s", got.Status)
	}
}

func TestStoreOpeningAvailabilityIsTheSameRuleAsApplyStore(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	scenes := []struct {
		name    string
		account func() ids.AccountID
		want    []seller.OpeningBlocker
		reason  apperr.Reason
		kind    apperr.Kind
	}{
		{"乾淨的帳號", func() ids.AccountID { return f.account(t) }, nil, apperr.Reason{}, 0},
		{"已有店家", func() ids.AccountID { id, _ := f.open(t); return id }, []seller.OpeningBlocker{seller.OpeningStoreExists}, apperr.Reason{}, apperr.KindAlreadyExists},
		{"帳號正在刪除", func() ids.AccountID {
			id := f.account(t)
			must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.identity.BeginDeletion(ctx, id) }))
			return id
		}, []seller.OpeningBlocker{seller.OpeningAccountDeleting}, apperr.Reason{}, apperr.KindFailedPrecondition},
		{"停權中、店已關閉", func() ids.AccountID {
			id, s := f.open(t)
			f.suspend(t, s.StoreID)
			_, err := sellerfixture.Close(ctx, f.db, f.seller, id)
			must(t, err)
			return id
		}, []seller.OpeningBlocker{seller.OpeningSuspended}, apperr.ReasonStoreOpeningSuspended, apperr.KindFailedPrecondition},
		{"終止合作、店已關閉", func() ids.AccountID { id, _, _ := f.terminated(t, seller.GroundFraud); return id }, []seller.OpeningBlocker{seller.OpeningTerminated}, apperr.ReasonStoreOpeningTerminated, apperr.KindFailedPrecondition},
		{"終止合作加停權", func() ids.AccountID {
			id, s := f.open(t)
			f.suspend(t, s.StoreID)
			f.effect(t, f.terminate(t, s.StoreID, seller.GroundFraud))
			if f.storeRow(t, s.StoreID).Status != seller.Closed {
				t.Fatal("終止之後關店")
			}
			return id
		}, []seller.OpeningBlocker{seller.OpeningTerminated, seller.OpeningSuspended}, apperr.ReasonStoreOpeningTerminated, apperr.KindFailedPrecondition},
		{"預告終止、賣家自己關店後預告隨之結束", func() ids.AccountID {
			id, s := f.open(t)
			f.terminate(t, s.StoreID, seller.GroundNotice)
			f.now = f.now.Add(time.Hour)
			_, err := sellerfixture.Close(ctx, f.db, f.seller, id)
			must(t, err)
			return id
		}, nil, apperr.Reason{}, 0},
	}
	for _, sc := range scenes {
		t.Run(sc.name, func(t *testing.T) {
			accountID := sc.account()
			got, err := f.seller.StoreOpening(ctx, accountID)
			must(t, err)
			if got.CanApply != (len(sc.want) == 0) || !slices.Equal(openingBlockers(got), sc.want) {
				t.Fatalf("StoreOpening = %+v，期望原因 %v", got, sc.want)
			}
			for _, u := range got.Unavailable {
				if u.Message.String() == "" || u.Message != u.Blocker.Text(uitext.ZhTW) {
					t.Fatalf("原因 %s 的句子 %q 不是該原因的文字", u.Blocker, u.Message)
				}
			}
			_, applyErr := f.seller.Apply(ctx, validApply(accountID))
			if got.CanApply != (applyErr == nil) {
				t.Fatalf("can_apply = %v 但 Apply 的結果是 %v", got.CanApply, applyErr)
			}
			if applyErr == nil {
				return
			}
			var ae *apperr.Error
			if !errors.As(applyErr, &ae) || apperr.KindOf(applyErr) != sc.kind || ae.Reason != sc.reason {
				t.Fatalf("Apply 的錯誤要對應清單的第一個原因：%v", applyErr)
			}
			if ae.Reason == (apperr.Reason{}) && errsentence.Of(ae) != got.Unavailable[0].Message.String() {
				t.Fatalf("Apply 的錯誤文字 %q 要等於可用性清單第一筆的文字 %q", errsentence.Of(ae), got.Unavailable[0].Message)
			}
		})
	}
	accountID, s := f.open(t)
	ends := f.now.Add(time.Hour)
	f.violate(t, s.StoreID, SeverityLow, MeasureSuspension, &ends)
	_, err := sellerfixture.Close(ctx, f.db, f.seller, accountID)
	must(t, err)
	if got, err := f.seller.StoreOpening(ctx, accountID); err != nil || got.CanApply || !slices.Equal(openingBlockers(got), []seller.OpeningBlocker{seller.OpeningSuspended}) {
		t.Fatalf("停權期間：%+v %v", got, err)
	}
	f.now = ends.Add(time.Second)
	if got, err := f.seller.StoreOpening(ctx, accountID); err != nil || !got.CanApply || len(got.Unavailable) != 0 {
		t.Fatalf("停權到期：%+v %v", got, err)
	}
	if _, err := f.seller.Apply(ctx, validApply(accountID)); err != nil {
		t.Fatalf("停權到期後 Apply 成功：%v", err)
	}
}

func openingBlockers(o seller.StoreOpening) []seller.OpeningBlocker {
	var out []seller.OpeningBlocker
	for _, u := range o.Unavailable {
		out = append(out, u.Blocker)
	}
	return out
}

func terminationGrounds(state StoreMeasures) []seller.TerminationGround {
	out := make([]seller.TerminationGround, len(state.Terminations))
	for i, o := range state.Terminations {
		out[i] = o.Ground
	}
	return out
}
