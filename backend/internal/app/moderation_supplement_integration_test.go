//go:build integration

package app

import (
	"bytes"
	"context"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *moderationDecideFixture) report(ctx context.Context, reporter ids.BuyerID, target moderation.Target) (moderation.SubmitResult, error) {
	return f.module.SubmitReport(ctx, moderation.SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: target, Category: policy.MisleadingInfo})
}

func TestDecideAndASupplementKeepTheLockOrder(t *testing.T) {
	t.Parallel()
	f := newModerationDecideFixture(t)
	ctx := context.Background()
	storeID := f.exposableStore(t)
	for range 10 {
		post := f.post(t, storeID, "貼文")
		target := moderation.Target{Kind: moderation.TargetPost, ContentID: post.ID}
		reporter, _ := f.newBuyer(t)
		c := f.submit(t, reporter, target, policy.MisleadingInfo).Case
		var decideErr, reportErr error
		runTogether(
			func() { decideErr = f.takedownDecision(ctx, c.ID) },
			func() { _, reportErr = f.report(ctx, reporter, target) },
		)
		if decideErr != nil && apperr.KindOf(decideErr) != apperr.KindVersionConflict {
			t.Fatalf("decide = %v", decideErr)
		}
		if reportErr != nil && apperr.KindOf(reportErr) != apperr.KindNotFound {
			t.Fatalf("report = %v", reportErr)
		}
	}
	f.assertNoLockProblems(t)
}

func TestTwoFirstReportsAtOnceOpenOneCase(t *testing.T) {
	t.Parallel()
	f := newModerationDecideFixture(t)
	ctx := context.Background()
	storeID := f.exposableStore(t)
	for range 10 {
		post := f.post(t, storeID, "貼文")
		buyerID, _ := f.newBuyer(t)
		for _, target := range []moderation.Target{{Kind: moderation.TargetPost, ContentID: post.ID}, {Kind: moderation.TargetBuyer, BuyerID: buyerID}} {
			first, _ := f.newBuyer(t)
			second, _ := f.newBuyer(t)
			var a, b moderation.SubmitResult
			var aErr, bErr error
			runTogether(
				func() { a, aErr = f.report(ctx, first, target) },
				func() { b, bErr = f.report(ctx, second, target) },
			)
			if aErr != nil || bErr != nil || a.Case.ID != b.Case.ID {
				t.Fatalf("同時的第一筆要併成一案：%v %v %s %s", aErr, bErr, a.Case.ID, b.Case.ID)
			}
		}
	}
	f.assertNoLockProblems(t)
}

func TestStoreReportWithAttachmentsKeepsTheLockOrder(t *testing.T) {
	t.Parallel()
	f := newModerationDecideFixture(t)
	ctx := context.Background()
	storeID := f.exposableStore(t)
	reporter, accountID := f.newBuyer(t)
	for range 2 {
		data := sellerfixture.EvidencePDF("附件" + uuid.New().String())
		staged, err := f.media.PutSecure(ctx, media.Uploader{AccountID: accountID}, bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.module.SubmitReport(ctx, moderation.SubmitInput{
			RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: moderation.Target{Kind: moderation.TargetStore, StoreID: storeID},
			Category: policy.Fraud, Description: "說明", EvidenceTokens: []string{staged.Token},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.submission_evidence"); n != 2 {
		t.Fatalf("附件 %d 個", n)
	}
	f.assertNoLockProblems(t)
}

func TestSupplementAndReporterAccountDeletionKeepTheLockOrder(t *testing.T) {
	t.Parallel()
	f := newModerationDecideFixture(t)
	ctx := context.Background()
	storeID := f.exposableStore(t)
	for range 5 {
		post := f.post(t, storeID, "貼文")
		target := moderation.Target{Kind: moderation.TargetPost, ContentID: post.ID}
		reporter, account := f.newBuyer(t)
		f.submit(t, reporter, target, policy.MisleadingInfo)
		var reportErr, deleteErr error
		runTogether(
			func() { _, reportErr = f.report(ctx, reporter, target) },
			func() {
				_, deleteErr = f.deletion.Request(ctx, offboarding.RequestInput{AccountID: account, Requester: offboarding.AccountOwner})
			},
		)
		if deleteErr != nil {
			t.Fatalf("delete = %v", deleteErr)
		}
		if reportErr != nil && apperr.KindOf(reportErr) != apperr.KindNotFound {
			t.Fatalf("report = %v", reportErr)
		}
		want := 2
		if reportErr != nil {
			want = 1
		}
		if n := f.count(t, `SELECT count(*) FROM moderation.report_submissions s JOIN moderation.reports r ON r.id = s.report_id
			WHERE r.reporter_buyer_id = $1`, reporter); n != want {
			t.Fatalf("送出紀錄 %d 筆，預期 %d（report=%v）", n, want, reportErr)
		}
	}
	f.assertNoLockProblems(t)
}
