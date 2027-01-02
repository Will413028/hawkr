//go:build integration

package social_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) measureSnapshotID(t *testing.T, measureID ids.MeasureID, kind string) uuid.UUID {
	t.Helper()
	for content, ref := range f.takedownEvidence[measureID] {
		if content.Kind == contentkind.Kind(kind) && ref.OwnerKind == contentkind.EvidenceOwnerSocial {
			return ref.SnapshotID
		}
	}
	t.Fatalf("措施 %s 沒有 %s 的快照參照", measureID, kind)
	return uuid.UUID{}
}

func (f *fixture) retainUntil(t *testing.T, snapshotID uuid.UUID, holderKind preservation.HolderKind, holderID uuid.UUID) *time.Time {
	t.Helper()
	var got *time.Time
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(),
		"SELECT until FROM preservation.holds WHERE owner_module = 'social' AND subject_id = ($1::uuid)::text AND holder_kind = $2 AND holder_id = $3", snapshotID, holderKind, holderID).Scan(&got))
	return got
}

func (f *fixture) registerPostImages(t *testing.T, storeID ids.StoreID, measureID ids.MeasureID, posts ...uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	for _, postID := range posts {
		content := ref(contentkind.Post, postID)
		snapshot := f.takedownEvidence[measureID][content]
		found := mustV[[]social.EvidenceSnapshot](t)(f.module.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{snapshot.SnapshotID}))
		choice := &contentaction.ImageChoice{}
		for _, s := range found {
			for _, image := range s.Content.Images {
				choice.AssetIDs = append(choice.AssetIDs, image.OriginalAssetID)
			}
		}
		must(t, f.db.InTx(ctx, func(ctx context.Context) error {
			_, err := f.module.RegisterViolatingImages(ctx, contentaction.SampleRegistration{
				MeasureID: measureID, StoreID: storeID, AccountID: f.store(t, storeID).AccountID, PrimaryCategory: policy.Spam,
				OccurredAt: f.clock(), Content: content, Snapshot: snapshot, Choice: choice,
			})
			return err
		}))
	}
}

func (f *fixture) snapshotBodies(t *testing.T, measureID ids.MeasureID) map[string]string {
	t.Helper()
	list := []uuid.UUID{}
	for _, ref := range f.takedownEvidence[measureID] {
		if ref.OwnerKind == contentkind.EvidenceOwnerSocial {
			list = append(list, ref.SnapshotID)
		}
	}
	snapshots := mustV[[]social.EvidenceSnapshot](t)(f.module.EvidenceSnapshotsByIDs(context.Background(), list))
	out := map[string]string{}
	for _, r := range snapshots {
		out[string(r.Kind)] = r.Content.Body
	}
	return out
}

func TestSocialTakedownSnapshotWrittenByOwnerInMeasureTransaction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	td := f.takedowns(t)
	w := f.takedownWorld(t)
	refs := []contentkind.ContentRef{ref(contentkind.Post, w.post.ID), ref(contentkind.Comment, w.comment.ID), ref(contentkind.ForumEntry, w.entry.ID)}

	errRollback := context.Canceled
	err := f.db.InTx(ctx, func(ctx context.Context) error {
		if _, err := f.module.ApplyTakedown(ctx, td.takedown(t, w.storeID, refs)); err != nil {
			return err
		}
		if n := f.scalar(t, "SELECT count(*) FROM social.evidence_snapshots"); n != 0 {
			t.Errorf("未提交的 transaction 之外不該看到快照：%d", n)
		}
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatal(err)
	}
	if n := f.scalar(t, "SELECT count(*) FROM social.evidence_snapshots"); n != 0 {
		t.Fatalf("措施回滾時快照跟著回滾：%d", n)
	}

	id := td.create(t, w.storeID, refs...)
	got := f.snapshotBodies(t, id)
	if len(got) != 3 || got["POST"] != "會被下架的貼文" || got["COMMENT"] != "會被下架的留言" || got["FORUM_ENTRY"] != "會被下架的討論" {
		t.Fatalf("措施提交後三則內容的快照都在：%v", got)
	}
	for _, kind := range []string{"POST", "COMMENT", "FORUM_ENTRY"} {
		snapshotID := f.measureSnapshotID(t, id, kind)
		if f.retainUntil(t, snapshotID, preservation.HolderMeasure, id.UUID()) != nil {
			t.Errorf("%s：措施生效中的快照應有 indefinite MEASURE hold", kind)
		}
	}
	if n := len(f.takedownEvidence[id]); n != 3 {
		t.Fatalf("下架要回傳三個內容的 owner 快照參照：%d", n)
	}
}

func TestSocialTakedownRegistersEligiblePostFingerprint(t *testing.T) {
	t.Parallel()
	f := setup(t)
	td := f.takedowns(t)
	w := f.takedownWorld(t)
	var hash pdq.Hash
	hash[0] = 12
	f.exec(t, `UPDATE media.assets SET pdq_hash = $2, pdq_quality = 80 WHERE id = $1`, f.postAsset(t, w.post.ID), hash[:])
	measureID := td.create(t, w.storeID, ref(contentkind.Post, w.post.ID))
	f.registerPostImages(t, w.storeID, measureID, w.post.ID)
	ownerID := f.store(t, w.storeID).AccountID
	var kind string
	var contentID uuid.UUID
	var gotOwner ids.AccountID
	var linked []ids.AccountID
	var gotHash []byte
	var quality int16
	var title string
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), `
SELECT content_kind, content_id, owner_account_id, linked_account_ids, pdq_hash, pdq_quality, title
FROM contentmatch.bank_entries WHERE measure_id = $1`, measureID).Scan(&kind, &contentID, &gotOwner, &linked, &gotHash, &quality, &title); err != nil {
		t.Fatal(err)
	}
	if kind != "POST" || contentID != w.post.ID || gotOwner != ownerID || len(linked) != 0 || !bytes.Equal(gotHash, hash[:]) || quality != 80 || title != "會被下架的貼文" {
		t.Fatalf("registered bank row = %s %s %s %v %x %d %q", kind, contentID, gotOwner, linked, gotHash, quality, title)
	}
}

func TestSocialTakedownSkipsLowQualityPostFingerprint(t *testing.T) {
	t.Parallel()
	f := setup(t)
	td := f.takedowns(t)
	w := f.takedownWorld(t)
	var lowHash, eligibleHash pdq.Hash
	lowHash[0], eligibleHash[0] = 13, 14
	f.exec(t, `UPDATE media.assets SET pdq_hash = $2, pdq_quality = 49 WHERE id = $1`, f.postAsset(t, w.post.ID), lowHash[:])
	f.exec(t, `UPDATE media.assets SET pdq_hash = $2, pdq_quality = 50 WHERE id = $1`, f.postAsset(t, w.other.ID), eligibleHash[:])
	measureID := td.create(t, w.storeID, ref(contentkind.Post, w.post.ID), ref(contentkind.Post, w.other.ID))
	f.registerPostImages(t, w.storeID, measureID, w.post.ID, w.other.ID)
	var contentID uuid.UUID
	var quality int16
	var hash []byte
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), `SELECT content_id, pdq_quality, pdq_hash FROM contentmatch.bank_entries WHERE measure_id = $1`, measureID).Scan(&contentID, &quality, &hash); err != nil {
		t.Fatal(err)
	}
	if count := f.scalar(t, `SELECT count(*) FROM contentmatch.bank_entries WHERE measure_id = $1`, measureID); count != 1 || contentID != w.other.ID || quality != 50 || !bytes.Equal(hash, eligibleHash[:]) {
		t.Fatalf("quality 49 must be skipped and quality 50 registered once: count=%d content=%s quality=%d hash=%x", count, contentID, quality, hash)
	}
}

func TestSocialSnapshotSurvivesAuthorEdit(t *testing.T) {
	t.Parallel()
	f := setup(t)
	td := f.takedowns(t)
	w := f.takedownWorld(t)
	refs := []contentkind.ContentRef{ref(contentkind.Post, w.post.ID), ref(contentkind.Comment, w.comment.ID)}
	id := td.create(t, w.storeID, refs...)

	f.exec(t, "UPDATE social.posts SET body = '作者改過的貼文' WHERE id = $1", w.post.ID)
	f.exec(t, "UPDATE social.comments SET body = '作者改過的留言' WHERE id = $1", w.comment.ID)
	got := f.snapshotBodies(t, id)
	if got["POST"] != "會被下架的貼文" || got["COMMENT"] != "會被下架的留言" {
		t.Fatalf("快照是措施當下的版本，不隨作者編輯改變：%v", got)
	}
}

func TestOwnerPurgeSkipsHeldSnapshot(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	td := f.takedowns(t)
	w := f.takedownWorld(t)
	held := td.create(t, w.storeID, ref(contentkind.Post, w.post.ID))

	must(t, f.module.PurgeStoreContent(ctx, w.storeID))
	if n := f.scalar(t, "SELECT count(*) FROM social.evidence_snapshots WHERE id = $1", f.measureSnapshotID(t, held, "POST")); n != 1 {
		t.Fatalf("保全中的快照不被店家清除刪掉：%d", n)
	}
}

func TestRetentionUsesLatestApplicableReason(t *testing.T) {
	t.Parallel()
	f := setup(t)
	td := f.takedowns(t)
	w := f.takedownWorld(t)
	first := td.create(t, w.storeID, ref(contentkind.Post, w.post.ID))
	snapshotID := f.measureSnapshotID(t, first, "POST")
	registry := preservation.New(preservation.Deps{DB: f.db, Now: f.clock})
	must(t, f.db.InTx(context.Background(), func(ctx context.Context) error {
		return registry.Release(ctx, preservation.OwnerSocial, preservation.Holder{Kind: preservation.HolderMeasure, ID: first.UUID()})
	}))
	measureOne, measureTwo := uuid.NewV7(), uuid.NewV7()
	firstUntil := f.clock().Add(retention.Period(retention.Appeal))
	secondUntil := firstUntil.Add(retention.Period(retention.Appeal))
	for _, holder := range []struct {
		id    uuid.UUID
		until time.Time
	}{{measureOne, firstUntil}, {measureTwo, secondUntil}} {
		must(t, f.db.InTx(context.Background(), func(ctx context.Context) error {
			if err := registry.Place(ctx, preservation.OwnerSocial, snapshotID, preservation.Holder{Kind: preservation.HolderMeasure, ID: holder.id}); err != nil {
				return err
			}
			return registry.SetUntil(ctx, preservation.OwnerSocial, preservation.Holder{Kind: preservation.HolderMeasure, ID: holder.id}, holder.until)
		}))
	}
	f.advance(firstUntil.Sub(f.clock()) + time.Second)
	var held []uuid.UUID
	must(t, f.db.InTx(context.Background(), func(ctx context.Context) error {
		var err error
		held, err = registry.PeekHeldSet(ctx, preservation.OwnerSocial, []uuid.UUID{snapshotID}, f.clock())
		return err
	}))
	if len(held) != 1 {
		t.Fatalf("稍晚的有效 holder 應保留快照：%v", held)
	}
	f.advance(secondUntil.Sub(f.clock()) + time.Second)
	mustV[int64](t)(f.module.CleanupEvidence(context.Background()))
	if n := f.scalar(t, "SELECT count(*) FROM social.evidence_snapshots WHERE id = $1", snapshotID); n != 0 {
		t.Fatalf("最後一個期限也過期後可清除快照：%d", n)
	}
}

func TestStoreRetirementQueuesContentPurgeWithoutChangingEvidenceHold(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	td := f.takedowns(t)
	w := f.takedownWorld(t)
	held := td.create(t, w.storeID, ref(contentkind.Post, w.post.ID))
	snapshotID := f.measureSnapshotID(t, held, "POST")
	at := f.clock()
	f.jobs.reset()
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return f.module.OnStoreRetired(ctx, seller.StoreRetired{StoreID: w.storeID, OccurredAt: at})
	}))
	if got := f.jobs.kinds(); len(got) != 1 || got[0] != "social.purge_store_content" {
		t.Fatalf("退場事件仍要排社群內容清除 job：%v", got)
	}
	if got := f.retainUntil(t, snapshotID, preservation.HolderMeasure, held.UUID()); got != nil {
		t.Fatalf("social StoreRetired 不更新 owner evidence hold：%v", got)
	}
	must(t, f.module.PurgeStoreContent(ctx, w.storeID))
	if n := f.scalar(t, "SELECT count(*) FROM social.evidence_snapshots WHERE id = $1", snapshotID); n != 1 {
		t.Fatalf("內容 purge 仍跳過 active-held snapshot：%d", n)
	}
}

func TestFreezeEvidenceForReportRunsInTheCallersTransaction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	w := f.takedownWorld(t)
	reportID := uuid.NewV7()
	freeze := func(ctx context.Context) error {
		_, err := f.module.FreezeEvidenceSnapshots(ctx, social.EvidenceFreezeInput{
			CaptureID: reportID, Holder: preservation.Holder{Kind: preservation.HolderReportCase, ID: reportID}, AccountID: idfixture.Account(1), CapturedAt: f.clock(),
			Refs: []social.EvidenceRef{{Kind: "POST", ID: w.post.ID}},
		})
		return err
	}
	errRollback := context.Canceled
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		if err := freeze(ctx); err != nil {
			return err
		}
		return errRollback
	}); !errors.Is(err, errRollback) {
		t.Fatal(err)
	}
	if n := f.scalar(t, "SELECT count(*) FROM social.evidence_snapshots WHERE capture_id = $1", reportID); n != 0 {
		t.Fatalf("呼叫方回滾時快照跟著回滾：%d", n)
	}
	must(t, f.db.InTx(ctx, freeze))
	must(t, f.db.InTx(ctx, freeze))
	if n := f.scalar(t, "SELECT count(*) FROM social.evidence_snapshots WHERE capture_id = $1", reportID); n != 1 {
		t.Fatalf("同一 capture 的相同版本重複凍結只有一份：%d", n)
	}
	if n := f.scalar(t, "SELECT count(*) FROM preservation.holds WHERE owner_module = 'social' AND subject_id = (SELECT id::text FROM social.evidence_snapshots WHERE capture_id = $1) AND holder_kind = 'REPORT_CASE' AND holder_id = $1", reportID); n != 1 {
		t.Fatalf("快照提交時必須同時有第一個 REPORT_CASE hold：%d", n)
	}
	if err := freeze(ctx); err == nil {
		t.Fatal("沒有呼叫方的 transaction 必須失敗")
	}
}

func TestConcurrentSameVersionFreezeDeletesLosingSecureCopy(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	storeID, accountID := f.exposableStore(t)
	post := f.publishedPost(t, storeID, "有圖片的貼文", "organic")
	snapshotID := uuid.NewV7()
	winnerSnapshotID := uuid.NewV7()
	var sourceID ids.AssetID
	var body string
	var authoredAt time.Time
	if err := f.db.Conn(ctx).QueryRow(ctx, `SELECT image_asset_id, body, created_at FROM social.posts WHERE id = $1`, post.ID).Scan(&sourceID, &body, &authoredAt); err != nil {
		t.Fatal(err)
	}
	contentHashInput, err := json.Marshal(struct {
		Body       string        `json:"body"`
		AuthoredAt time.Time     `json:"authored_at"`
		PostID     uuid.UUID     `json:"post_id"`
		ThreadID   uuid.UUID     `json:"thread_id"`
		StoreID    ids.StoreID   `json:"store_id"`
		AuthorKind string        `json:"author_kind"`
		AuthorID   ids.StoreID   `json:"author_id"`
		ImageIDs   []ids.AssetID `json:"image_ids"`
	}{Body: body, AuthoredAt: authoredAt.UTC(), PostID: post.ID, StoreID: storeID, AuthorKind: "STORE", AuthorID: storeID, ImageIDs: []ids.AssetID{sourceID}})
	if err != nil {
		t.Fatal(err)
	}
	contentHash := sha256.Sum256(contentHashInput)
	capturedAt := f.clock()
	var losingCopyID ids.AssetID
	f.posts.mu.Lock()
	f.posts.afterSecureCopy = func(copyID ids.AssetID) error {
		losingCopyID = copyID
		_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO social.evidence_snapshots
			(id, capture_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content, content_sha256, created_at)
			VALUES ($1, $2, 'POST', $3, $4, 'STORE', $4, $5, '{"body":"winner"}', $6, $5)`,
			winnerSnapshotID, snapshotID, post.ID, storeID, capturedAt, contentHash[:])
		return err
	}
	f.posts.mu.Unlock()
	result, err := f.module.FreezeEvidenceSnapshots(ctx, social.EvidenceFreezeInput{
		CaptureID: snapshotID, Holder: preservation.Holder{Kind: preservation.HolderReportCase, ID: snapshotID}, AccountID: accountID, CapturedAt: capturedAt,
		Refs: []social.EvidenceRef{{Kind: "POST", ID: post.ID}},
	})
	if err == nil {
		t.Fatal("evidence freeze outside the caller transaction must fail")
	}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		var freezeErr error
		result, freezeErr = f.module.FreezeEvidenceSnapshots(ctx, social.EvidenceFreezeInput{
			CaptureID: snapshotID, Holder: preservation.Holder{Kind: preservation.HolderReportCase, ID: snapshotID}, AccountID: accountID, CapturedAt: capturedAt,
			Refs: []social.EvidenceRef{{Kind: "POST", ID: post.ID}},
		})
		return freezeErr
	}); err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 || result[0].ID != winnerSnapshotID {
		t.Fatalf("freeze should reuse the concurrently inserted snapshot: result=%+v losingCopy=%s", result, losingCopyID)
	}
	if losingCopyID.IsZero() || f.assetState(t, losingCopyID) != "DELETING" {
		t.Fatalf("losing SECURE copy should be marked deleted: asset=%s state=%s", losingCopyID, f.assetState(t, losingCopyID))
	}
}

func TestReportEvidenceFreezeMissingTargetReturnsTypedNotFound(t *testing.T) {
	t.Parallel()
	f := setup(t)
	captureID := uuid.NewV7()
	err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		_, err := f.module.FreezeEvidenceSnapshots(ctx, social.EvidenceFreezeInput{
			CaptureID: captureID, Holder: preservation.Holder{Kind: preservation.HolderReportCase, ID: captureID},
			AccountID: idfixture.Account(1), CapturedAt: f.clock(), Refs: []social.EvidenceRef{{Kind: "POST", ID: uuid.NewV7()}},
		})
		return err
	})
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("missing report target must return typed NotFound: %v", err)
	}
}

func TestEvidenceExcerptsReturnsPrefixAndImageCount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	td := f.takedowns(t)
	w := f.takedownWorld(t)
	id := td.create(t, w.storeID, ref(contentkind.Post, w.post.ID))
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE social.evidence_snapshots SET content = jsonb_set(jsonb_set(content, '{body}', to_jsonb($1::text)), '{images}', '[{}]'::jsonb) WHERE id=$2::uuid", "abcdef", f.measureSnapshotID(t, id, "POST")); err != nil {
		t.Fatal(err)
	}
	rows := mustV[[]social.EvidenceExcerpt](t)(f.module.EvidenceExcerpts(ctx, []uuid.UUID{f.measureSnapshotID(t, id, "POST")}, 3))
	if len(rows) != 1 || rows[0].Excerpt != "abc" || len([]rune(rows[0].Excerpt)) != 3 || rows[0].ImageCount != 1 || rows[0].PostID != w.post.ID {
		t.Fatalf("excerpts=%+v", rows)
	}
}
