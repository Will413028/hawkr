//go:build integration

package seller_test

import (
	"context"
	"testing"
	"uuid"

	modsharedpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	adminmoderationconnect "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1/moderationv1connect"

	"connectrpc.com/connect"

	modpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
)

func TestAdminMatchReviewGetResolvePermissionsAndAudit(t *testing.T) {
	t.Parallel()
	f := setupAdmin(t)
	ctx := context.Background()
	_, source := f.newSeller(t, "來源店")
	_, target := f.newSeller(t, "目標店")
	sourceContent := f.seedContent(t, source.StoreID)
	targetContent := f.seedContent(t, target.StoreID)
	rootResult, err := f.governance.CreateMeasure(ctx, connect.NewRequest(f.takedownRequest(source.StoreID, &modsharedpb.ContentRef{
		Kind: commonpb.SubjectKind_SUBJECT_KIND_POST, Id: sourceContent.post.String(),
	})))
	if err != nil {
		t.Fatal(err)
	}
	rootID := ids.MustParse[ids.MeasureID](rootResult.Msg.GetMeasure().GetId())
	candidateID := ids.New[ids.BankEntryID](uuid.NewV7)
	var hash pdq.Hash
	hash[0] = 0x73
	registration := contentmatch.Registration{
		SnapshotID: uuid.NewV7(),
		AssetID:    ids.New[ids.AssetID](uuid.NewV7),
		ID:         candidateID, MeasureID: rootID, RootMeasureID: rootID, ApplicableKinds: []contentkind.Kind{contentkind.Post},
		ContentKind: contentkind.Post, ContentID: sourceContent.post, OwnerAccountID: source.AccountID,
		Fingerprint: hash, Quality: 92, Title: "示範貼文", CreatedAt: f.now(),
	}
	if err := f.db.InTx(ctx, func(tx context.Context) error {
		return f.matcher.Register(tx, registration)
	}); err != nil {
		t.Fatal(err)
	}
	snapshotID := uuid.NewV7()
	if _, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO social.evidence_snapshots (id, capture_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content, content_sha256, created_at)
VALUES ($1, $1, 'POST', $2, $3, 'STORE', $3, now(), '{}', sha256('{}'), now())`, snapshotID, targetContent.post, target.StoreID); err != nil {
		t.Fatal(err)
	}
	evidence := contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: snapshotID}
	var assessed moderation.AssessRepostResult
	if err := f.db.InTx(ctx, func(tx context.Context) error {
		var err error
		assessed, err = f.moderation.AssessRepostInTx(tx, moderation.AssessRepostInput{
			StoreID: target.StoreID, Content: contentkind.ContentRef{Kind: contentkind.Post, ID: targetContent.post}, Identity: "identity",
			Candidate: contentmatch.Candidate{
				ID: candidateID, MeasureID: rootID, RootMeasureID: rootID, ContentKind: registration.ContentKind,
				ContentID: registration.ContentID, OwnerAccountID: registration.OwnerAccountID,
				Fingerprint: hash, Quality: registration.Quality, Title: registration.Title,
			},
			PDQDistance: 18, TitleJaccard: 0.5, EvidenceRef: &evidence, ContentAssetID: ids.New[ids.AssetID](uuid.NewV7),
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if assessed.Review == nil {
		t.Fatal("assessment did not create a review")
	}
	reviewID := assessed.Review.ID.String()
	for name, client := range map[string]adminmoderationconnect.ModerationAdminServiceClient{
		"customer": f.governanceCustomer, "anonymous": f.governanceAnon,
	} {
		_, err := client.GetMatchReview(ctx, connect.NewRequest(&modpb.GetMatchReviewRequest{Id: reviewID}))
		if err == nil {
			t.Fatalf("%s could read a match review", name)
		}
		want := connect.CodePermissionDenied
		if name == "anonymous" {
			want = connect.CodeUnauthenticated
		}
		if connect.CodeOf(err) != want {
			t.Fatalf("%s get code=%s, want %s: %v", name, connect.CodeOf(err), want, err)
		}
	}
	got, err := f.governance.GetMatchReview(ctx, connect.NewRequest(&modpb.GetMatchReviewRequest{Id: reviewID}))
	if err != nil {
		t.Fatal(err)
	}
	if got.Msg.GetReview().GetId() != reviewID || got.Msg.GetReview().GetStatus() != modpb.MatchReviewStatus_MATCH_REVIEW_STATUS_OPEN ||
		got.Msg.GetReview().GetStoreId() != sid(target.StoreID) || got.Msg.GetReview().GetSourceMeasureId() != rootID.String() ||
		got.Msg.GetReview().GetEntryMeasureId() != rootID.String() || got.Msg.GetReview().GetContentId() != targetContent.post.String() || !got.Msg.GetReview().GetCanResolve() {
		t.Fatalf("GetMatchReview = %+v", got.Msg.GetReview())
	}
	resolve := func(etag string) (*connect.Response[modpb.ResolveMatchReviewResponse], error) {
		return f.governance.ResolveMatchReview(ctx, connect.NewRequest(&modpb.ResolveMatchReviewRequest{
			Id: reviewID, Etag: etag, Decision: modpb.MatchReviewDecision_MATCH_REVIEW_DECISION_CONFIRM,
			Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM, Severity: modsharedpb.ViolationSeverity_VIOLATION_SEVERITY_UNSPECIFIED,
			SnapshotId: evidence.SnapshotID.String(),
		}))
	}
	if n := f.count(t, "SELECT count(*) FROM adminaudit.records WHERE target_type = 'match_review' AND target_id = $1", reviewID); n != 0 {
		t.Fatalf("review was audited before resolve: %d", n)
	}
	if _, err := resolve("999"); connect.CodeOf(err) != connect.CodeAborted {
		t.Fatalf("stale resolve error=%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM adminaudit.records WHERE target_type = 'match_review' AND target_id = $1", reviewID); n != 0 {
		t.Fatalf("version-conflict transaction wrote audit: %d", n)
	}
	resolved, err := resolve(got.Msg.GetReview().GetEtag())
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Msg.GetReview().GetStatus() != modpb.MatchReviewStatus_MATCH_REVIEW_STATUS_CONFIRMED || resolved.Msg.GetMeasure() == nil {
		t.Fatalf("resolved response = %+v", resolved.Msg)
	}
	if n := f.count(t, "SELECT count(*) FROM adminaudit.records WHERE target_type = 'match_review' AND target_id = $1", reviewID); n != 1 {
		t.Fatalf("successful resolve audit rows=%d", n)
	}
}
