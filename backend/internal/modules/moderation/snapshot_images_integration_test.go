//go:build integration

package moderation

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/governance"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type countedMedia struct {
	*sellerfixture.Media
	reads      int
	beforeRead func()
}

func (m *countedMedia) ReadSecure(ctx context.Context, id ids.AssetID) (io.ReadCloser, string, error) {
	m.reads++
	if m.beforeRead != nil {
		m.beforeRead()
	}
	return m.Media.ReadSecure(ctx, id)
}

func (f *fixture) countImageReads() *countedMedia {
	counted := &countedMedia{Media: f.media}
	d := f.module.d
	f.module.governance = governance.New(governance.Deps{
		DB: f.db, Media: counted, Now: f.clock, Preservation: d.Preservation,
		Snapshots: snapshotImages{social: d.Social, review: d.Review, im: d.IM, catalog: d.Catalog, buyer: d.Buyer, seller: d.Seller},
	})
	return counted
}

func (f *fixture) confirmedPublicImage(t *testing.T, accountID ids.AccountID) ids.AssetID {
	t.Helper()
	var id ids.AssetID
	token := f.stageAs(t, accountID)
	must(t, f.db.InTx(context.Background(), func(ctx context.Context) error {
		asset, err := f.media.Confirm(ctx, sellerfixture.Uploader{AccountID: accountID}, token, sellerfixture.VisibilityPublic)
		id = asset.ID
		return err
	}))
	return id
}

type imagedSnapshot struct {
	owner  string
	id     uuid.UUID
	images []ids.AssetID
}

func (f *fixture) imagedSnapshotOf(t *testing.T, owner string, report SubmitResult) imagedSnapshot {
	t.Helper()
	s := imagedSnapshot{owner: owner, id: report.Report.EvidenceSnapshotID}
	d := f.module.d
	ids, err := snapshotImages{social: d.Social, review: d.Review, im: d.IM, catalog: d.Catalog, buyer: d.Buyer, seller: d.Seller}.SnapshotImageIDs(context.Background(), owner, s.id)
	must(t, err)
	if len(ids) == 0 {
		t.Fatalf("%s snapshot %s has no images", owner, s.id)
	}
	s.images = ids
	return s
}

func (f *fixture) reportedPost(t *testing.T) imagedSnapshot {
	t.Helper()
	w := f.world(t)
	reporter, _ := f.newBuyer(t)
	return f.imagedSnapshotOf(t, "SOCIAL", f.submit(t, reporter, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.Spam))
}

func (f *fixture) reportedSnapshots(t *testing.T) []imagedSnapshot {
	t.Helper()
	ctx := context.Background()
	storeID, _ := f.exposableStore(t)
	reporter, _ := f.newBuyer(t)

	author := f.buyerProfile(t)
	written := f.reviewBy(t, author, storeID, 4, "附圖評價", f.stageAs(t, author.AccountID))
	reviewed := f.imagedSnapshotOf(t, "REVIEW", f.submit(t, reporter, Target{Kind: TargetReview, ContentID: written.ID}, policy.Spam))

	chatter, _ := f.newBuyer(t)
	_, messages := f.seedChat(t, chatter, storeID, 3, 2)
	chat := f.submitChat(t, messages[3], storeID)

	target, accountID := f.newBuyer(t)
	profile := mustV[buyer.Profile](t)(f.buyer.Profile(ctx, accountID))
	token := f.stageAs(t, accountID)
	mustV[buyer.Profile](t)(f.buyer.UpdateProfile(ctx, buyer.UpdateProfileInput{BuyerID: target, ExpectedVersion: profile.Version, AvatarStagedToken: &token}))
	avatar := f.imagedSnapshotOf(t, "BUYER", f.submit(t, reporter, Target{Kind: TargetBuyer, BuyerID: target}, policy.Spam))

	s := f.shop(t)
	f.exec(t, `INSERT INTO catalog.product_images (product_id, kind, position, asset_id, object_key, alt) VALUES ($1, 'GALLERY', 0, $2, 'products/a.png', '正面')`, s.product, f.confirmedPublicImage(t, s.account))
	product := f.imagedSnapshotOf(t, "CATALOG", f.send(t, storeReport(reporter, productTarget(s.product), policy.Fraud)))

	current := mustV[seller.Store](t)(f.sellerRd.Store(ctx, s.storeID))
	mustV[seller.Store](t)(f.seller.UpdateProfile(ctx, seller.UpdateProfileInput{StoreID: s.storeID, ExpectedVersion: current.Version, LogoToken: f.stageAs(t, s.account), UploaderID: s.account}, nil))
	store := f.imagedSnapshotOf(t, "SELLER", f.send(t, storeReport(reporter, storeTarget(s.storeID), policy.Fraud)))

	return []imagedSnapshot{f.reportedPost(t), reviewed, f.imagedSnapshotOf(t, "IM", chat), avatar, product, store}
}

func (f *fixture) submitChat(t *testing.T, messageID uuid.UUID, reporterStoreID ids.StoreID) SubmitResult {
	t.Helper()
	return mustV[SubmitResult](t)(f.module.SubmitReport(context.Background(), SubmitInput{RequestID: new(uuid.New()), ReporterStoreID: reporterStoreID, Target: Target{Kind: TargetChatMessage, ContentID: messageID}, Category: policy.Harassment}))
}

func (f *fixture) readImage(admin ids.AdminID, snapshot uuid.UUID, asset ids.AssetID) ([]byte, error) {
	content, err := f.module.ReadSnapshotImage(context.Background(), ReadSnapshotImageInput{AdminID: admin, SnapshotID: snapshot, AssetID: asset})
	if err != nil {
		return nil, err
	}
	defer func() { _ = content.Body.Close() }()
	return io.ReadAll(content.Body)
}

func (f *fixture) imageAccesses(t *testing.T) int {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM moderation.snapshot_image_accesses")
}

func (f *fixture) processImageCopies(t *testing.T) {
	t.Helper()
	_, err := f.media.ProcessCopies(context.Background())
	must(t, err)
}

func TestEveryOwnersSnapshotImageIsReadableAndEveryReadIsRecorded(t *testing.T) {
	t.Parallel()
	f := setup(t)
	snapshots := f.reportedSnapshots(t)
	want := 0
	for _, s := range snapshots {
		_, err := f.readImage(idfixture.Admin(11), s.id, s.images[0])
		if apperr.KindOf(err) != apperr.KindUnavailable || errors.Is(err, ErrFileMissing) {
			t.Fatalf("%s pending copy: %v", s.owner, err)
		}
		want++
	}
	f.processImageCopies(t)
	for _, s := range snapshots {
		for range 2 {
			data, err := f.readImage(idfixture.Admin(11), s.id, s.images[0])
			if err != nil || len(data) == 0 {
				t.Fatalf("%s: %d bytes err=%v", s.owner, len(data), err)
			}
			want++
		}
		if n := f.count(t, `SELECT count(*) FROM moderation.snapshot_image_accesses WHERE snapshot_owner_kind = $1 AND snapshot_id = $2 AND asset_id = $3 AND admin_id = '00000000-0000-7000-8000-00000000000b' AND accessed_at = $4`, s.owner, s.id, s.images[0], f.clock()); n != 3 {
			t.Fatalf("%s accesses = %d", s.owner, n)
		}
	}
	if n := f.imageAccesses(t); n != want {
		t.Fatalf("accesses = %d, want %d", n, want)
	}
}

func TestSnapshotImageReadsOutsideTheSnapshotOrModerationAreRefusedWithoutARecord(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	first, second, unreferenced := f.reportedPost(t), f.reportedPost(t), f.reportedPost(t)
	f.processImageCopies(t)
	f.exec(t, `UPDATE moderation.report_submissions SET evidence_snapshot_id = $2 WHERE evidence_snapshot_id = $1`, unreferenced.id, uuid.NewV7())
	rows, err := f.social.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{first.id})
	must(t, err)
	original := rows[0].Content.Images[0].OriginalAssetID
	counted := f.countImageReads()
	for name, in := range map[string]struct {
		snapshot uuid.UUID
		asset    ids.AssetID
	}{
		"another snapshot's image":   {first.id, second.images[0]},
		"original asset id":          {first.id, original},
		"unknown snapshot":           {uuid.NewV7(), first.images[0]},
		"snapshot not in moderation": {unreferenced.id, unreferenced.images[0]},
	} {
		if _, err := f.readImage(idfixture.Admin(11), in.snapshot, in.asset); apperr.KindOf(err) != apperr.KindNotFound {
			t.Errorf("%s: %v", name, err)
		}
	}
	if n := f.imageAccesses(t); n != 0 || counted.reads != 0 {
		t.Fatalf("refused reads left %d records and reached media %d times", n, counted.reads)
	}
}

func TestASnapshotReferencedOnlyByAMeasureOrAMatchReviewIsReadable(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	ctx := context.Background()
	reporter, _ := f.newBuyer(t)
	report := f.submit(t, reporter, Target{Kind: TargetPost, ContentID: w.post.ID}, policy.Spam)
	byMeasure := f.imagedSnapshotOf(t, "SOCIAL", report)
	byReview := f.reportedPost(t)
	f.processImageCopies(t)
	root := f.contentMatchRoot(t, w.storeID, contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, policy.Spam, SeverityLow)
	f.exec(t, `UPDATE moderation.measure_contents SET evidence_owner_kind = 'SOCIAL', evidence_snapshot_id = $2 WHERE measure_id = $1`, root.ID, byMeasure.id)
	f.exec(t, `INSERT INTO moderation.match_reviews (id, match_event_id, store_id, account_id, source_measure_id, content_kind, content_id, evidence_owner_kind, evidence_snapshot_id, opened_at, due_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, 'POST', $6, 'SOCIAL', $7, $8, $9, $8, $8)`, uuid.NewV7(), uuid.NewV7(), w.storeID, w.storeAccount, root.ID, uuid.NewV7(), byReview.id, f.clock(), f.clock().Add(48*time.Hour))
	f.exec(t, `UPDATE moderation.report_submissions SET evidence_snapshot_id = $1 WHERE evidence_snapshot_id = ANY($2)`, uuid.NewV7(), []uuid.UUID{byMeasure.id, byReview.id})
	for name, s := range map[string]imagedSnapshot{"measure only": byMeasure, "match review only": byReview} {
		if _, err := f.module.ReadSnapshotImage(ctx, ReadSnapshotImageInput{AdminID: idfixture.Admin(11), SnapshotID: s.id, AssetID: s.images[0]}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestASnapshotImageIsNotReadWithoutARecordAndIsGoneWithItsSnapshot(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.reportedPost(t)
	f.processImageCopies(t)
	counted := f.countImageReads()
	f.exec(t, "ALTER TABLE moderation.snapshot_image_accesses ADD CONSTRAINT test_no_writes CHECK (false) NOT VALID")
	if _, err := f.readImage(idfixture.Admin(11), s.id, s.images[0]); err == nil || counted.reads != 0 {
		t.Fatalf("read without a record: err=%v reads=%d", err, counted.reads)
	}
	f.exec(t, "ALTER TABLE moderation.snapshot_image_accesses DROP CONSTRAINT test_no_writes")
	f.exec(t, "DELETE FROM social.evidence_snapshots WHERE id = $1", s.id)
	if _, err := f.readImage(idfixture.Admin(11), s.id, s.images[0]); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("cleared snapshot: %v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.snapshot_image_accesses"); n != 0 || counted.reads != 0 {
		t.Fatalf("records=%d reads=%d", n, counted.reads)
	}
}

func TestAFileClearedBetweenTheRecordAndTheReadIsNotFoundInsteadOfMissing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	s := f.reportedPost(t)
	f.processImageCopies(t)
	shop := f.shop(t)
	reporter, account := f.newBuyer(t)
	in := storeReport(reporter, storeTarget(shop.storeID), policy.Fraud)
	in.EvidenceTokens, _ = f.attachments(t, account, 1)
	r := f.send(t, in)
	f.dismiss(t, r.Case)
	f.advance(appealPeriod)
	media := f.countImageReads()
	media.beforeRead = func() { must(t, f.module.Retention().PurgeExpiredReports(ctx)) }
	_, err := f.module.ReadEvidence(ctx, ReadEvidenceInput{AdminID: idfixture.Admin(9), Kind: EvidenceReport, RefID: r.Report.ID.UUID()})
	if apperr.KindOf(err) != apperr.KindNotFound || errors.Is(err, ErrFileMissing) || media.reads != 1 {
		t.Fatalf("attachment cleared before the read: err=%v reads=%d", err, media.reads)
	}
	media.beforeRead = func() {
		f.exec(t, "UPDATE media.asset_copy_requests SET completed_at = NULL, failed_at = $2 WHERE asset_id = $1", s.images[0], f.clock())
		f.exec(t, "DELETE FROM social.evidence_snapshots WHERE id = $1", s.id)
	}
	_, err = f.readImage(idfixture.Admin(11), s.id, s.images[0])
	if apperr.KindOf(err) != apperr.KindNotFound || errors.Is(err, ErrFileMissing) || media.reads != 2 {
		t.Fatalf("snapshot cleared before the read: err=%v reads=%d", err, media.reads)
	}
}

func TestAFailedImageCopyIsAMissingFile(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.reportedPost(t)
	f.exec(t, "UPDATE media.asset_copy_requests SET completed_at = NULL, failed_at = $2 WHERE asset_id = $1", s.images[0], f.clock())
	_, err := f.readImage(idfixture.Admin(11), s.id, s.images[0])
	if !errors.Is(err, ErrFileMissing) {
		t.Fatalf("failed copy: %v", err)
	}
}

func TestSnapshotImageAccessesRejectBadRows(t *testing.T) {
	t.Parallel()
	f := setup(t)
	for name, row := range map[string]struct {
		owner string
		admin *ids.AdminID
	}{"unknown owner kind": {"ORDER", new(idfixture.Admin(9))}, "no admin": {"SOCIAL", nil}} {
		_, err := f.db.Conn(context.Background()).Exec(context.Background(), `INSERT INTO moderation.snapshot_image_accesses (access_id, snapshot_owner_kind, snapshot_id, asset_id, admin_id, accessed_at)
			VALUES ($1, $2, $3, $4, $5, $6)`, uuid.NewV7(), row.owner, uuid.NewV7(), uuid.NewV7(), row.admin, f.clock())
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestAMatchReviewKnowsTheSnapshotOfTheContentItsSampleCameFrom(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	_, store := f.open(t)
	source := contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}
	root := f.contentMatchRoot(t, store.StoreID, source, policy.Spam, SeverityLow)
	candidate := f.registerMatchCandidate(t, root, root, contentkind.Post)
	candidate.ContentKind, candidate.ContentID = source.Kind, source.ID
	assessed, err := f.assessMatch(t, AssessRepostInput{Identity: "identity", StoreID: store.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}, Candidate: candidate, PDQDistance: 17})
	must(t, err)
	snapshot := uuid.NewV7()
	f.exec(t, `UPDATE moderation.measure_contents SET evidence_owner_kind = 'SOCIAL', evidence_snapshot_id = $2 WHERE measure_id = $1`, root.ID, snapshot)
	review, err := f.module.GetMatchReview(ctx, assessed.Review.ID)
	must(t, err)
	want := contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: snapshot}
	if review.EntryEvidenceRef == nil || *review.EntryEvidenceRef != want {
		t.Fatalf("entry evidence = %+v", review.EntryEvidenceRef)
	}
}
