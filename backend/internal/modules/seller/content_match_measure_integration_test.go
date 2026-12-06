//go:build integration

package seller_test

import (
	"context"
	"slices"
	"testing"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func TestContentMatchMeasureUsesSystemActorAndCitesExistingFinding(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.open(t)
	findingMeasure := f.violate(t, s.StoreID, SeverityLow, MeasureWarning, nil)
	created := record[MeasureCreated](f)
	findingID := findingMeasure.Findings[0].ID
	content := ContentRef{Kind: ContentPost, ID: uuid.NewV7()}
	matchEventID := uuid.NewV7()
	in := CreateContentMatchMeasureInput{
		MatchEventID: matchEventID, StoreID: s.StoreID, StatementToSeller: "內容比對命中",
		CitedFindingIDs: []uuid.UUID{findingID}, Takedown: ContentTakedown{Contents: targetsOf([]ContentRef{content})},
	}
	findingsBefore := f.count(t, "SELECT count(*) FROM seller.violations")
	var first CreateMeasureResult
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		var err error
		first, err = f.module.CreateContentMatchMeasureInTx(ctx, in)
		return err
	}))
	if first.Replayed || first.Measure.Creator.AdminID != nil || first.Measure.Creator.SystemCause == nil || *first.Measure.Creator.SystemCause != MeasureSystemCauseContentMatch ||
		!first.Measure.AutomatedDetection || first.Measure.AutomatedDecision != "FULLY" {
		t.Fatalf("內容比對措施作者與 automated：%+v", first.Measure)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.violations"); n != findingsBefore {
		t.Fatalf("自動下架不能新增認定：before=%d after=%d", findingsBefore, n)
	}
	if len(first.Measure.Findings) != 1 || first.Measure.Findings[0].ID != findingID || len(first.Measure.Revisions) != 1 ||
		first.Measure.Revisions[0].Author.AdminID != nil || first.Measure.Revisions[0].Author.SystemCause == nil || *first.Measure.Revisions[0].Author.SystemCause != MeasureSystemCauseContentMatch {
		t.Fatalf("措施只引用既有認定，初版作者也是系統：%+v", first.Measure)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.governance_notes WHERE measure_id = $1", first.Measure.ID); n != 0 {
		t.Fatalf("系統措施不能建立管理員內部註記：%d", n)
	}
	if got := created.all(); len(got) != 1 || got[0].MeasureID != first.Measure.ID || got[0].PrimaryCategory != findingMeasure.Findings[0].Category || len(got[0].Contents) != 1 || got[0].Contents[0] != content {
		t.Fatalf("MeasureCreated：%+v", got)
	}
	var replay CreateMeasureResult
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		var err error
		replay, err = f.module.CreateContentMatchMeasureInTx(ctx, in)
		return err
	}))
	if !replay.Replayed || replay.Measure.ID != first.Measure.ID || len(created.all()) != 1 {
		t.Fatalf("同一個比對事件重送必須沿用原措施：result=%+v events=%+v", replay, created.all())
	}
}

func TestMeasuresLinkedSourceIndexExcludesContentMatchDerivations(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.open(t)
	source := f.violate(t, s.StoreID, SeverityLow, MeasureWarning, nil)
	create := func() Measure {
		input := CreateContentMatchMeasureInput{
			MatchEventID: uuid.NewV7(), StoreID: s.StoreID, StatementToSeller: "比對命中",
			CitedFindingIDs: []uuid.UUID{source.Findings[0].ID},
			Takedown:        ContentTakedown{Contents: targetsOf([]ContentRef{{Kind: ContentPost, ID: uuid.NewV7()}})},
		}
		var result CreateMeasureResult
		must(t, f.db.InTx(ctx, func(ctx context.Context) error {
			var err error
			result, err = f.module.CreateContentMatchMeasureInTx(ctx, input)
			return err
		}))
		return result.Measure
	}
	first, second := create(), create()
	for _, measure := range []Measure{first, second} {
		_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.measures SET derived_from_measure_id = $1, derivation = 'CONTENT_MATCH' WHERE id = $2", source.ID, measure.ID)
		must(t, err)
	}
	if got := f.count(t, "SELECT count(*) FROM seller.measures WHERE derived_from_measure_id = $1 AND account_id = $2 AND derivation = 'CONTENT_MATCH' AND status = 'ENFORCED'", source.ID, s.AccountID); got != 2 {
		t.Fatalf("content match derivations=%d want 2", got)
	}
}

func TestContentMatchReplayWithDifferentContentsReturnsRequestIDInvalidInput(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.open(t)
	finding := f.takedownTargetsWithCategory(t, s.StoreID, targetsOf([]ContentRef{{Kind: ContentPost, ID: uuid.NewV7()}}), policy.Harassment).Findings[0]
	base := CreateContentMatchMeasureInput{
		MatchEventID: uuid.NewV7(), StoreID: s.StoreID, StatementToSeller: "內容比對命中",
		CitedFindingIDs: []uuid.UUID{finding.ID}, Takedown: ContentTakedown{Contents: targetsOf([]ContentRef{{Kind: ContentPost, ID: uuid.NewV7()}})},
	}
	create := func(in CreateContentMatchMeasureInput) error {
		return f.db.InTx(ctx, func(ctx context.Context) error {
			_, err := f.module.CreateContentMatchMeasureInTx(ctx, in)
			return err
		})
	}
	must(t, create(base))
	base.Takedown.Contents = targetsOf([]ContentRef{{Kind: ContentPost, ID: uuid.NewV7()}})
	err := create(base)
	if apperr.KindOf(err) != apperr.KindInvalidInput || !slices.Equal(errField(err), []string{"RequestID"}) {
		t.Fatalf("同事件、同店家、不同內容必須回 RequestID InvalidInput：%v", err)
	}
}

func TestContentMatchRejectsCitedFindingInapplicableToContentKind(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.open(t)
	finding := f.takedownTargetsWithCategory(t, s.StoreID, targetsOf([]ContentRef{{Kind: ContentPost, ID: uuid.NewV7()}}), policy.Harassment).Findings[0]
	in := CreateContentMatchMeasureInput{
		MatchEventID: uuid.NewV7(), StoreID: s.StoreID, StatementToSeller: "內容比對命中",
		CitedFindingIDs: []uuid.UUID{finding.ID}, Takedown: ContentTakedown{Contents: targetsOf([]ContentRef{{Kind: ContentProduct, ID: uuid.NewV7()}})},
	}
	err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		_, err := f.module.CreateContentMatchMeasureInTx(ctx, in)
		return err
	})
	if apperr.KindOf(err) != apperr.KindInvalidInput || !slices.Equal(errField(err), []string{"Violation.CitedFindingIDs[0]"}) {
		t.Fatalf("不適用於下架內容種類的引用認定必須拒絕：%v", err)
	}
}

func TestAdminTakedownAllowsCitedFindingOfInapplicableContentKind(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.open(t)
	finding := f.takedownTargetsWithCategory(t, s.StoreID, targetsOf([]ContentRef{{Kind: ContentPost, ID: uuid.NewV7()}}), policy.Harassment).Findings[0]
	in := f.takedownFrom(s.StoreID, []ContentRef{{Kind: ContentProduct, ID: uuid.NewV7()}})
	in.Violation = &ViolationBasis{CitedFindingIDs: []uuid.UUID{finding.ID}}
	result, err := f.module.CreateMeasure(context.Background(), in)
	must(t, err)
	if len(result.Measure.Findings) != 1 || result.Measure.Findings[0].ID != finding.ID {
		t.Fatalf("管理員建立的下架措施須保留引用認定：%+v", result.Measure.Findings)
	}
}

func TestConcurrentContentMatchMeasureUsesMatchEventIDAsGlobalIdempotencyKey(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, firstStore := f.open(t)
	_, secondStore := f.open(t)
	firstFinding := f.violate(t, firstStore.StoreID, SeverityLow, MeasureWarning, nil).Findings[0].ID
	secondFinding := f.violate(t, secondStore.StoreID, SeverityLow, MeasureWarning, nil).Findings[0].ID
	created := record[MeasureCreated](f)
	matchEventID := uuid.NewV7()
	inputs := []CreateContentMatchMeasureInput{
		{MatchEventID: matchEventID, StoreID: firstStore.StoreID, StatementToSeller: "比對命中", CitedFindingIDs: []uuid.UUID{firstFinding}, Takedown: ContentTakedown{Contents: targetsOf(takedownContents(1))}},
		{MatchEventID: matchEventID, StoreID: secondStore.StoreID, StatementToSeller: "比對命中", CitedFindingIDs: []uuid.UUID{secondFinding}, Takedown: ContentTakedown{Contents: targetsOf(takedownContents(1))}},
	}
	lock, err := f.db.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = lock.Rollback(ctx) }()
	_, err = lock.Exec(ctx, "LOCK TABLE seller.measures IN SHARE MODE")
	must(t, err)
	type result struct {
		value CreateMeasureResult
		err   error
	}
	results := make(chan result, len(inputs))
	for _, in := range inputs {
		go func(in CreateContentMatchMeasureInput) {
			var value CreateMeasureResult
			err := f.db.InTx(ctx, func(ctx context.Context) error {
				var err error
				value, err = f.module.CreateContentMatchMeasureInTx(ctx, in)
				return err
			})
			results <- result{value: value, err: err}
		}(in)
	}
	f.waitForLockWaiters(t, int64(len(inputs)))
	must(t, lock.Rollback(ctx))
	createdCount, rejectedCount := 0, 0
	for range inputs {
		got := <-results
		switch {
		case got.err == nil:
			createdCount++
		case apperr.KindOf(got.err) == apperr.KindInvalidInput:
			rejectedCount++
		default:
			t.Fatalf("同一個事件 ID 的不同建立者請求：%v", got.err)
		}
	}
	if createdCount != 1 || rejectedCount != 1 || len(created.all()) != 1 {
		t.Fatalf("系統 partial unique 必須讓全域冪等競態只建立一筆：created=%d rejected=%d events=%d", createdCount, rejectedCount, len(created.all()))
	}
	if n := f.count(t, "SELECT count(*) FROM seller.measures WHERE request_id = $1 AND system_cause = 'CONTENT_MATCH'", matchEventID); n != 1 {
		t.Fatalf("同一個比對事件只能有一筆措施：%d", n)
	}
}
