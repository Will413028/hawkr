//go:build integration

package moderation

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func TestReportFreezesOwnerSnapshotAndCaseHoldsReference(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	r := f.submit(t, reporter, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.Spam)
	var owner string
	var snapshotID uuid.UUID
	err := f.db.Conn(context.Background()).QueryRow(context.Background(), `
		SELECT evidence_owner_kind, evidence_snapshot_id
		FROM moderation.report_submissions WHERE report_id = $1 AND seq = 0`, r.Report.ID).Scan(&owner, &snapshotID)
	if err != nil {
		t.Fatal(err)
	}
	if owner != "SOCIAL" || snapshotID == uuid.Nil() || r.Report.EvidenceSnapshotID != snapshotID {
		t.Fatalf("檢舉應只參照 social 擁有的快照：owner=%q id=%s report=%+v", owner, snapshotID, r.Report)
	}
	if n := f.count(t, `SELECT count(*) FROM social.evidence_snapshots WHERE id = $1 AND capture_id = $2`, snapshotID, r.Case.ID); n != 1 {
		t.Fatalf("owner 模組應在檢舉 transaction 內寫入並保全快照：%d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM preservation.holds WHERE owner_module = 'social' AND subject_id = ($1::uuid)::text AND holder_kind = 'REPORT_CASE' AND holder_id = $2 AND until IS NULL`, snapshotID, r.Case.ID); n != 1 {
		t.Fatalf("owner transaction 應為案件 snapshot 放置 indefinite hold：%d", n)
	}
	var source, secure uuid.UUID
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), `
		SELECT (image->>'original_asset_id')::uuid, (image->>'secure_asset_id')::uuid
		FROM social.evidence_snapshots e CROSS JOIN LATERAL jsonb_array_elements(e.content->'images') image
		WHERE e.id = $1`, snapshotID).Scan(&source, &secure); err != nil {
		t.Fatal(err)
	}
	if source == secure || secure == uuid.Nil() || f.assetState(t, secure) != "ACTIVE" {
		t.Fatalf("快照圖片應指向 secure 副本：source=%s secure=%s", source, secure)
	}
}

func TestStoreRetirementKeepsOpenCaseHold(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID, storeAccount := f.exposableStoreOnIdentityAccount(t)
	measuredPost := f.post(t, storeID, "已有措施的貼文")
	measureReporter, _ := f.newBuyer(t)
	measureCase := f.submit(t, measureReporter, Target{Kind: TargetPost, ContentID: measuredPost.ID}, policy.MisleadingInfo)
	decision := mustV[CaseDetail](t)(f.module.DecideCase(ctx, DecideInput{
		CaseID: measureCase.Case.ID, Version: measureCase.Case.Version, Actor: adminaudit.Actor{AdminID: 9, Action: "/test/Decide"},
		Decision: DecisionViolation, Category: policy.MisleadingInfo, Action: ActionTakedown, Text: "不實資訊", Severity: string(SeverityValues()[0]),
	}))
	if decidedMeasure(decision) == nil {
		t.Fatal("案件應建立內容下架措施")
	}
	post := f.post(t, storeID, "退場時仍有案件引用的貼文")
	reporter, _ := f.newBuyer(t)
	report := f.submit(t, reporter, Target{Kind: TargetPost, ContentID: post.ID}, policy.Spam)
	if n := f.count(t, `SELECT count(*) FROM preservation.holds WHERE owner_module = 'social' AND subject_id = ($1::uuid)::text AND holder_kind = 'REPORT_CASE' AND holder_id = $2 AND until IS NULL`, report.Report.EvidenceSnapshotID, report.Case.ID); n != 1 {
		t.Fatalf("開啟案件應有 indefinite hold：%d", n)
	}
	registry := preservation.New(f.db, f.clock)
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.Place(ctx, preservation.OwnerSocial, report.Report.EvidenceSnapshotID, preservation.Holder{Kind: preservation.HolderReportCase, ID: *decidedMeasure(decision)}, func(ctx context.Context, id uuid.UUID) (bool, error) {
			var found bool
			err := f.db.Conn(ctx).QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM social.evidence_snapshots WHERE id = $1)`, id).Scan(&found)
			return found, err
		})
	}))
	if _, err := sellerfixture.Close(ctx, f.db, f.seller, storeAccount); err != nil {
		t.Fatalf("關店：%v", err)
	}
	f.advance(seller.StoreRetireAfter + time.Second)
	if _, err := f.seller.PurgePII(ctx); err != nil {
		t.Fatalf("退場：%v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM preservation.holds WHERE owner_module = 'social' AND subject_id = ($1::uuid)::text AND holder_kind = 'REPORT_CASE' AND holder_id = $2 AND until IS NULL`, report.Report.EvidenceSnapshotID, report.Case.ID); n != 1 {
		t.Fatalf("店家退場不得設定或縮短開啟案件的 hold：%d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM preservation.holds WHERE owner_module = 'social' AND subject_id = ($1::uuid)::text AND holder_kind = 'REPORT_CASE' AND holder_id = $2 AND until IS NULL`, report.Report.EvidenceSnapshotID, *decidedMeasure(decision)); n != 1 {
		t.Fatalf("店家退場不得更新任何 REPORT_CASE hold：%d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM social.evidence_snapshots WHERE id = $1`, report.Report.EvidenceSnapshotID); n != 1 {
		t.Fatalf("仍有開啟案件 hold 的 snapshot 必須保留：%d", n)
	}
}

func TestSameVersionReportsShareSnapshotAndEditedVersionGetsNewSnapshot(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	firstReporter, _ := f.newBuyer(t)
	secondReporter, _ := f.newBuyer(t)
	thirdReporter, _ := f.newBuyer(t)
	first := f.submit(t, firstReporter, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.Spam)
	f.advance(time.Minute)
	second := f.submit(t, secondReporter, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.Spam)
	if first.Report.ID == second.Report.ID || first.Report.EvidenceSnapshotID != second.Report.EvidenceSnapshotID {
		t.Fatalf("相同版本的不同檢舉要保留各自 report 並共用 snapshot：first=%+v second=%+v", first.Report, second.Report)
	}
	if first.Report.CreatedAt.Equal(second.Report.CreatedAt) {
		t.Fatalf("每筆檢舉要保留自己的送出時間：first=%s second=%s", first.Report.CreatedAt, second.Report.CreatedAt)
	}
	var original uuid.UUID
	if err := f.db.Conn(ctx).QueryRow(ctx, `
		SELECT (image->>'original_asset_id')::uuid
		FROM social.evidence_snapshots e CROSS JOIN LATERAL jsonb_array_elements(e.content->'images') image
		WHERE e.id = $1`, first.Report.EvidenceSnapshotID).Scan(&original); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM social.evidence_snapshots WHERE content_kind = 'POST' AND content_id = $1`, w.post.ID); n != 1 {
		t.Fatalf("同一內容版本只存一份 owner snapshot：%d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM media.asset_copy_requests WHERE source_asset_id = $1`, original); n != 1 {
		t.Fatalf("相同版本的兩筆檢舉只複製一次媒體：%d", n)
	}
	f.exec(t, "UPDATE social.posts SET body = '編輯後的版本', version = version + 1 WHERE id = $1", w.post.ID)
	third := f.submit(t, thirdReporter, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.Spam)
	if third.Report.EvidenceSnapshotID == first.Report.EvidenceSnapshotID {
		t.Fatalf("編輯後版本應使用新的 owner snapshot：first=%s third=%s", first.Report.EvidenceSnapshotID, third.Report.EvidenceSnapshotID)
	}
	if n := f.count(t, `SELECT count(*) FROM social.evidence_snapshots WHERE content_kind = 'POST' AND content_id = $1`, w.post.ID); n != 2 {
		t.Fatalf("原版本與編輯後版本各保留一份 owner snapshot：%d", n)
	}
}

func TestExpiredSnapshotIsNotReusedForNewReport(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	reporter, _ := f.newBuyer(t)
	first := f.submit(t, reporter, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.Spam)
	mustV[CaseDetail](t)(f.module.DecideCase(ctx, DecideInput{
		CaseID: first.Case.ID, Version: first.Case.Version, Actor: adminaudit.Actor{AdminID: 9, Action: "/test/Decide"}, Decision: DecisionNoViolation,
	}))
	var firstUntil time.Time
	if err := f.db.Conn(ctx).QueryRow(ctx, `SELECT until FROM preservation.holds WHERE owner_module = 'social' AND subject_id = ($1::uuid)::text AND holder_kind = 'REPORT_CASE' AND holder_id = $2`, first.Report.EvidenceSnapshotID, first.Case.ID).Scan(&firstUntil); err != nil {
		t.Fatal(err)
	}
	var original uuid.UUID
	if err := f.db.Conn(ctx).QueryRow(ctx, `
		SELECT (image->>'original_asset_id')::uuid
		FROM social.evidence_snapshots e CROSS JOIN LATERAL jsonb_array_elements(e.content->'images') image
		WHERE e.id = $1`, first.Report.EvidenceSnapshotID).Scan(&original); err != nil {
		t.Fatal(err)
	}
	f.advance(firstUntil.Sub(f.clock()) + time.Second)
	if _, err := f.social.CleanupEvidence(ctx); err != nil {
		t.Fatalf("過期 snapshot 清理：%v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM social.evidence_snapshots WHERE id = $1`, first.Report.EvidenceSnapshotID); n != 0 {
		t.Fatalf("所有 hold 到期後應立即刪除 snapshot：%d", n)
	}
	second := f.submit(t, reporter, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.Spam)
	if second.Report.EvidenceSnapshotID == first.Report.EvidenceSnapshotID {
		t.Fatalf("過期 snapshot 不得重用：first=%s second=%s", first.Report.EvidenceSnapshotID, second.Report.EvidenceSnapshotID)
	}
	if n := f.count(t, `SELECT count(*) FROM media.asset_copy_requests WHERE source_asset_id = $1`, original); n != 2 {
		t.Fatalf("刪除過期 snapshot 後的新檢舉須重新複製媒體：%d", n)
	}
}

func TestReportLockOrderQuotaOwnerThenCase(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	ctx := context.Background()
	day := twtime.Day(f.clock())
	f.exec(t, `INSERT INTO moderation.reporter_daily_counts (reporter_buyer_id, day, submitted) VALUES ($1, $2, $3)`, reporter, day, DailyReportLimit)
	ownerTx, err := f.db.Pool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ownerTx.Rollback(context.Background()) })
	if _, err := ownerTx.Exec(ctx, `SELECT id FROM social.posts WHERE id = $1 FOR NO KEY UPDATE`, w.post.ID); err != nil {
		t.Fatal(err)
	}
	limitedCtx, cancelLimited := context.WithTimeout(ctx, 2*time.Second)
	_, limitedErr := f.module.SubmitReport(limitedCtx, SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: Target{Kind: TargetPost, ContentID: w.post.ID}, Category: policy.Spam})
	cancelLimited()
	if kindOf(limitedErr) != apperr.KindResourceExhausted {
		t.Fatalf("quota precheck must reject before waiting on the owner row: %v", limitedErr)
	}
	if n := f.count(t, `SELECT count(*) FROM moderation.cases WHERE target_kind = 'POST' AND content_id = $1`, w.post.ID); n != 0 {
		t.Fatalf("quota rejection must not insert a case: %d", n)
	}
	f.exec(t, `UPDATE moderation.reporter_daily_counts SET submitted = $2 WHERE reporter_buyer_id = $1`, reporter, DailyReportLimit-1)
	var blockerPID int
	if err := ownerTx.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&blockerPID); err != nil {
		t.Fatal(err)
	}
	type result struct {
		value SubmitResult
		err   error
	}
	done := make(chan result, 1)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		submitCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		value, err := f.module.SubmitReport(submitCtx, SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: Target{Kind: TargetPost, ContentID: w.post.ID}, Category: policy.Spam})
		done <- result{value: value, err: err}
	}()
	deadline := time.Now().Add(10 * time.Second)
	blockedOnOwner := false
	for time.Now().Before(deadline) {
		select {
		case got := <-done:
			_ = ownerTx.Rollback(ctx)
			wg.Wait()
			t.Fatalf("report finished before the owner lock was released: %v", got.err)
		default:
		}
		if f.count(t, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND $1::int = ANY(pg_blocking_pids(pid)) AND query ILIKE '%social.posts%' AND query ILIKE '%FOR NO KEY UPDATE%'`, blockerPID) > 0 {
			blockedOnOwner = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !blockedOnOwner {
		_ = ownerTx.Rollback(ctx)
		wg.Wait()
		t.Fatal("report did not wait for the owner content row after passing quota precheck")
	}
	if n := f.count(t, `SELECT count(*) FROM moderation.cases WHERE target_kind = 'POST' AND content_id = $1`, w.post.ID); n != 0 {
		_ = ownerTx.Rollback(ctx)
		wg.Wait()
		t.Fatalf("owner freeze must finish before case insertion: %d", n)
	}
	if err := ownerTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	got := <-done
	wg.Wait()
	if got.err != nil {
		t.Fatalf("report after releasing owner row: %v", got.err)
	}
	if got.value.Case.ID == uuid.Nil() || got.value.Report.EvidenceSnapshotID == uuid.Nil() {
		t.Fatalf("report should create the case after owner freeze: %+v", got.value)
	}
}

func TestConcurrentSameCaseReportsCopyMediaOnce(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	firstReporter, _ := f.newBuyer(t)
	secondReporter, _ := f.newBuyer(t)
	type result struct {
		submit SubmitResult
		err    error
	}
	results := make(chan result, 2)
	for _, reporter := range []int64{firstReporter, secondReporter} {
		go func(reporter int64) {
			submit, err := f.module.SubmitReport(context.Background(), SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: Target{Kind: TargetPost, ContentID: w.post.ID}, Category: policy.Spam})
			results <- result{submit: submit, err: err}
		}(reporter)
	}
	first, second := <-results, <-results
	if first.err != nil || second.err != nil {
		t.Fatalf("concurrent reports failed: first=%v second=%v", first.err, second.err)
	}
	if first.submit.Case.ID != second.submit.Case.ID || first.submit.Report.EvidenceSnapshotID != second.submit.Report.EvidenceSnapshotID {
		t.Fatalf("reports must converge on one case and snapshot: first=%+v second=%+v", first.submit, second.submit)
	}
	caseID, snapshotID := first.submit.Case.ID, first.submit.Report.EvidenceSnapshotID
	if n := f.count(t, "SELECT count(*) FROM social.evidence_snapshots WHERE capture_id = $1", caseID); n != 1 {
		t.Fatalf("one case must have one captured snapshot: %d", n)
	}
	var original uuid.UUID
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), `
		SELECT (image->>'original_asset_id')::uuid
		FROM social.evidence_snapshots e CROSS JOIN LATERAL jsonb_array_elements(e.content->'images') image
		WHERE e.id = $1`, snapshotID).Scan(&original); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, "SELECT count(*) FROM media.asset_copy_requests WHERE source_asset_id = $1", original); n != 1 {
		t.Fatalf("same-case concurrent reports must copy media once: %d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM preservation.holds WHERE owner_module = 'social' AND subject_id = ($1::uuid)::text AND holder_kind = 'REPORT_CASE' AND holder_id = $2", snapshotID, caseID); n != 1 {
		t.Fatalf("the shared snapshot must have one case hold and no orphan hold: %d", n)
	}
}

func TestTakedownAfterAuthorEditReferencesReportedVersion(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	reporter, _ := f.newBuyer(t)
	r := f.submit(t, reporter, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.MisleadingInfo)
	f.exec(t, "UPDATE social.posts SET body = '作者後來編輯的版本' WHERE id = $1", w.post.ID)
	d := mustV[CaseDetail](t)(f.module.DecideCase(ctx, DecideInput{
		CaseID: r.Case.ID, Version: r.Case.Version, Actor: adminaudit.Actor{AdminID: 9, Action: "/test/Decide"},
		Decision: DecisionViolation, Category: policy.MisleadingInfo, Action: ActionTakedown,
		Text: "貼文含不實資訊", Severity: string(SeverityValues()[0]),
	}))
	if decidedMeasure(d) == nil {
		t.Fatal("案件應建立內容下架措施")
	}
	var evidenceID uuid.UUID
	if err := f.db.Conn(ctx).QueryRow(ctx, `SELECT evidence_snapshot_id FROM moderation.measure_contents WHERE measure_id = $1 AND content_id = $2`, *decidedMeasure(d), w.post.ID).Scan(&evidenceID); err != nil {
		t.Fatal(err)
	}
	if evidenceID != r.Report.EvidenceSnapshotID {
		t.Fatalf("措施要參照檢舉當下的 owner snapshot：measure=%s report=%s", evidenceID, r.Report.EvidenceSnapshotID)
	}
	rows, err := f.social.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{evidenceID})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || !strings.Contains(rows[0].Content.Body, "貼文") || strings.Contains(rows[0].Content.Body, "後來編輯") {
		t.Fatalf("措施應保留被檢舉版本：%+v", rows)
	}
}

func TestPurgedContentStillHasReportedSnapshot(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	reporter, _ := f.newBuyer(t)
	r := f.submit(t, reporter, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.MisleadingInfo)
	must(t, f.social.PurgeStoreContent(ctx, w.storeID))
	rows, err := f.social.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{r.Report.EvidenceSnapshotID})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ContentID != w.post.ID || rows[0].StoreID != w.storeID || !strings.Contains(rows[0].Content.Body, "貼文") || len(rows[0].Content.Images) != 1 {
		t.Fatalf("清除原貼文後仍要保留被檢舉版本與歸屬：%+v", rows)
	}
	secure := rows[0].Content.Images[0].SecureAssetID
	if secure == rows[0].Content.Images[0].OriginalAssetID || f.assetState(t, secure) != "ACTIVE" {
		t.Fatalf("清除原貼文後證據圖片副本仍須保留：%+v", rows[0].Content.Images[0])
	}
}

func TestReportEvidenceReceivesCaseClosureRetention(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	reporter, _ := f.newBuyer(t)
	r := f.submit(t, reporter, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.Spam)
	f.advance(2 * time.Hour)
	closedAt := f.clock()
	mustV[CaseDetail](t)(f.module.DecideCase(ctx, DecideInput{CaseID: r.Case.ID, Version: r.Case.Version, Actor: adminaudit.Actor{AdminID: 9, Action: "/test/Decide"}, Decision: DecisionNoViolation}))
	want, ok := retention.Until(retention.Applicable{Reason: retention.Appeal, From: closedAt})
	if !ok {
		t.Fatal("案件結案應套用申覆保存期")
	}
	rows, err := f.social.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{r.Report.EvidenceSnapshotID})
	if err != nil {
		t.Fatal(err)
	}
	var holdUntil time.Time
	if err := f.db.Conn(ctx).QueryRow(ctx, `SELECT until FROM preservation.holds WHERE owner_module = 'social' AND subject_id = ($1::uuid)::text AND holder_kind = 'REPORT_CASE' AND holder_id = $2`, r.Report.EvidenceSnapshotID, r.Case.ID).Scan(&holdUntil); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || !holdUntil.Equal(want.Truncate(time.Microsecond)) {
		t.Fatalf("案件結案應設定 preservation hold 申覆期限：rows=%+v until=%s want=%s", rows, holdUntil, want)
	}
}

func TestBuyerReportSnapshotSurvivesPIIClear(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	target, accountID := f.newBuyer(t)
	profile := mustV[buyer.Profile](t)(f.buyer.Profile(ctx, accountID))
	token := f.stageAs(t, accountID)
	mustV[buyer.Profile](t)(f.buyer.UpdateProfile(ctx, buyer.UpdateProfileInput{BuyerID: target, ExpectedVersion: profile.Version, AvatarStagedToken: &token}))
	var originalAvatar uuid.UUID
	if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT avatar_asset_id FROM buyer.buyers WHERE buyer_id = $1", target).Scan(&originalAvatar); err != nil {
		t.Fatal(err)
	}
	reporter, _ := f.newBuyer(t)
	r := f.submit(t, reporter, Target{Kind: TargetBuyer, BuyerID: target}, policy.Spam)
	must(t, sellerfixture.RequestDeletion(ctx, f.db, f.identity, f.buyer, f.seller, accountID, false))
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return f.buyer.OnAccountErasable(ctx, sellerfixture.AccountErasable(accountID))
	}))
	must(t, f.buyer.CleanupPII(ctx))
	if n := f.count(t, "SELECT count(*) FROM buyer.buyers WHERE buyer_id = $1 AND pii_cleared_at IS NOT NULL AND display_name IS NULL", target); n != 1 {
		t.Fatalf("買家 PII 應已清理：%d", n)
	}
	rows, err := f.buyer.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{r.Report.EvidenceSnapshotID})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Content.DisplayName == "" || rows[0].Content.Avatar == nil || rows[0].Content.Avatar.OriginalAssetID != originalAvatar {
		t.Fatalf("清理買家 PII 不得刪除仍在保全中的檢舉證據：%+v", rows)
	}
	secure := rows[0].Content.Avatar.SecureAssetID
	if secure == originalAvatar || f.assetState(t, secure) != "ACTIVE" {
		t.Fatalf("買家頭像證據副本應被保全：%+v", rows[0].Content.Avatar)
	}
}

func TestReviewReportFreezesReviewAndReply(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID, _ := f.exposableStore(t)
	author := f.buyerProfile(t)
	reporter, _ := f.newBuyer(t)
	r := f.reviewBy(t, author, storeID, 4, "報告時的評價", f.stageAs(t, author.AccountID))
	st := mustV[seller.Store](t)(f.sellerRd.Store(ctx, storeID))
	mustV[review.Review](t)(f.review.Reply(ctx, review.ReplyInput{Store: st, ReviewID: r.ID, Content: "報告時的店家回覆"}))
	report := f.submit(t, reporter, Target{Kind: TargetReview, ContentID: r.ID}, policy.Spam)
	rows, err := f.review.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{report.Report.EvidenceSnapshotID})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Kind != "REVIEW" || rows[0].Content.Rating != 4 || rows[0].Content.Body != "報告時的評價" || rows[0].Content.ReplyBody != "報告時的店家回覆" || len(rows[0].Content.Images) != 1 {
		t.Fatalf("REVIEW 證據應含評分、本文、圖片與店家回覆：%+v", rows)
	}
	image := rows[0].Content.Images[0]
	if image.SecureAssetID == image.OriginalAssetID || f.assetState(t, image.SecureAssetID) != "ACTIVE" {
		t.Fatalf("評價證據的圖片副本應保留：%+v", image)
	}
	f.exec(t, "UPDATE review.reviews SET content = '編輯後的評價', reply_content = '編輯後的店家回覆' WHERE id = $1", r.ID)
	rows, err = f.review.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{report.Report.EvidenceSnapshotID})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Content.Body != "報告時的評價" || rows[0].Content.ReplyBody != "報告時的店家回覆" {
		t.Fatalf("評價編輯後的證據仍須是檢舉當下版本：%+v", rows)
	}
}

func TestSharedSnapshotKeepsHoldWhileAnyReferrerActive(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	reporter, _ := f.newBuyer(t)
	first := f.submit(t, reporter, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.Spam)
	measureOne, measureTwo := uuid.NewV7(), uuid.NewV7()
	registry := preservation.New(f.db, f.clock)
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		exists := func(ctx context.Context, id uuid.UUID) (bool, error) {
			var found bool
			err := f.db.Conn(ctx).QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM social.evidence_snapshots WHERE id = $1)", id).Scan(&found)
			return found, err
		}
		if err := registry.Place(ctx, preservation.OwnerSocial, first.Report.EvidenceSnapshotID, preservation.Holder{Kind: preservation.HolderMeasure, ID: measureOne}, exists); err != nil {
			return err
		}
		return registry.Place(ctx, preservation.OwnerSocial, first.Report.EvidenceSnapshotID, preservation.Holder{Kind: preservation.HolderMeasure, ID: measureTwo}, exists)
	}))
	f.advance(24 * time.Hour)
	closedAt := f.clock()
	mustV[CaseDetail](t)(f.module.DecideCase(ctx, DecideInput{CaseID: first.Case.ID, Version: first.Case.Version, Actor: adminaudit.Actor{AdminID: 9, Action: "/test/Decide"}, Decision: DecisionNoViolation}))
	measureOneUntil := closedAt.AddDate(0, 0, 60)
	measureTwoUntil := closedAt.AddDate(0, 0, 90)
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.SetUntil(ctx, preservation.OwnerSocial, preservation.Holder{Kind: preservation.HolderMeasure, ID: measureOne}, measureOneUntil)
	}))
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.SetUntil(ctx, preservation.OwnerSocial, preservation.Holder{Kind: preservation.HolderMeasure, ID: measureTwo}, measureTwoUntil)
	}))
	var caseUntil time.Time
	if err := f.db.Conn(ctx).QueryRow(ctx, `SELECT until FROM preservation.holds WHERE owner_module = 'social' AND subject_id = ($1::uuid)::text AND holder_kind = 'REPORT_CASE' AND holder_id = $2`, first.Report.EvidenceSnapshotID, first.Case.ID).Scan(&caseUntil); err != nil {
		t.Fatal(err)
	}
	if !caseUntil.After(closedAt) {
		t.Fatalf("closed case hold should remain active through its appeal period: %s", caseUntil)
	}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.SetUntil(ctx, preservation.OwnerSocial, preservation.Holder{Kind: preservation.HolderMeasure, ID: measureOne}, closedAt.Add(-time.Second))
	}))
	assertHeld := func(want bool) {
		t.Helper()
		var ids []uuid.UUID
		if err := f.db.InTx(ctx, func(ctx context.Context) error {
			var err error
			ids, err = registry.HeldSet(ctx, preservation.OwnerSocial, []uuid.UUID{first.Report.EvidenceSnapshotID}, f.clock())
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if (len(ids) == 1) != want {
			t.Fatalf("snapshot held=%v; want %v, active holds=%v", len(ids) == 1, want, ids)
		}
	}
	assertHeld(true)
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.SetUntil(ctx, preservation.OwnerSocial, preservation.Holder{Kind: preservation.HolderMeasure, ID: measureTwo}, closedAt.Add(-time.Second))
	}))
	assertHeld(true)
	f.advance(caseUntil.Sub(f.clock()) + time.Second)
	assertHeld(false)
}

func TestConcurrentMutualBuyerReportsBothSucceed(t *testing.T) {
	t.Parallel()
	f := setup(t)
	buyerOne, _ := f.newBuyer(t)
	buyerTwo, _ := f.newBuyer(t)
	results := make(chan error, 2)
	for _, in := range []SubmitInput{
		{RequestID: new(uuid.New()), ReporterBuyerID: buyerOne, Target: Target{Kind: TargetBuyer, BuyerID: buyerTwo}, Category: policy.Spam},
		{RequestID: new(uuid.New()), ReporterBuyerID: buyerTwo, Target: Target{Kind: TargetBuyer, BuyerID: buyerOne}, Category: policy.Spam},
	} {
		go func(in SubmitInput) { _, err := f.module.SubmitReport(context.Background(), in); results <- err }(in)
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Fatalf("互相檢舉應在不同買家列鎖下都成功：%v", err)
		}
	}
}

func TestClosingACaseEndsItsHoldsOfEverySnapshotOwner(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	reporter, _ := f.newBuyer(t)
	report := f.submit(t, reporter, commentTarget(w.comment), policy.Spam)
	registry := preservation.New(f.db, f.clock)
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		for _, owner := range preservation.SnapshotOwners() {
			holder := preservation.Holder{Kind: preservation.HolderReportCase, ID: report.Case.ID}
			if err := registry.Place(ctx, owner, uuid.NewV7(), holder, func(context.Context, uuid.UUID) (bool, error) { return true, nil }); err != nil {
				return err
			}
		}
		return nil
	}))
	if _, err := f.decideHide(t, report.Case.ID, report.Case.Version); err != nil {
		t.Fatal(err)
	}
	open := f.count(t, `SELECT count(*) FROM preservation.holds WHERE holder_kind = 'REPORT_CASE' AND holder_id = $1 AND until IS NULL`, report.Case.ID)
	owners := f.count(t, `SELECT count(DISTINCT owner_module) FROM preservation.holds WHERE holder_kind = 'REPORT_CASE' AND holder_id = $1`, report.Case.ID)
	if open != 0 || owners != len(preservation.SnapshotOwners()) {
		t.Fatalf("結案後仍無到期日的保存登記 %d 筆，擁有者 %d 個", open, owners)
	}
}
