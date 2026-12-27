package seller

import (
	"testing"
	"time"
	"uuid"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
)

func wantWire(t *testing.T, label string, got *commonpb.Deadline, want *model.Deadline) {
	t.Helper()
	if want == nil {
		if got != nil {
			t.Errorf("%s：義務不在，欄位不該設：%v", label, got)
		}
		return
	}
	if got == nil {
		t.Errorf("%s：義務還在，欄位要有值", label)
		return
	}
	if !got.GetStartTime().AsTime().Equal(want.Start) || !got.GetDueTime().AsTime().Equal(want.Due) {
		t.Errorf("%s：開始 %v、期限 %v，預期 %v、%v", label, got.GetStartTime().AsTime(), got.GetDueTime().AsTime(), want.Start, want.Due)
	}
}

func TestEveryDeadlineFieldIsEmittedOnlyWhileTheObligationExists(t *testing.T) {
	start := governanceNow
	dl := func(startOffset, dueOffset time.Duration) *model.Deadline {
		return &model.Deadline{Start: start.Add(startOffset), Due: start.Add(dueOffset)}
	}

	report := foodSafetyReport()
	report.TriageDeadline = dl(time.Minute, 4*time.Hour)
	wantWire(t, "Report.triage_deadline", toReport(report).GetTriageDeadline(), report.TriageDeadline)
	report.TriageDeadline = nil
	wantWire(t, "Report.triage_deadline（分案後）", toReport(report).GetTriageDeadline(), nil)

	c := caseFixture(moderation.CaseFacts{})
	c.DecideDeadline = dl(2*time.Minute, 72*time.Hour)
	wantWire(t, "Case.decide_deadline", toCase(c).GetDecideDeadline(), c.DecideDeadline)
	c.DecideDeadline = nil
	wantWire(t, "Case.decide_deadline（結案後）", toCase(c).GetDecideDeadline(), nil)

	m := riskMeasureFixture()
	m.ReviewDeadline = dl(4*time.Minute, 7*24*time.Hour)
	wantWire(t, "Measure.review_deadline", ToAdminMeasure(m).GetReviewDeadline(), m.ReviewDeadline)
	m.ReviewDeadline = nil
	wantWire(t, "Measure.review_deadline（結束後）", ToAdminMeasure(m).GetReviewDeadline(), nil)
	request := moderation.MeasureRequest{ID: uuid.NewV7(), Kind: moderation.RequestKindAppeal, State: moderation.RequestPending, SubmittedAt: start, DecideDeadline: dl(0, 7*24*time.Hour)}
	wantWire(t, "MeasureRequest.decide_deadline", ToAdminRequest(request).GetDecideDeadline(), request.DecideDeadline)
	request.DecideDeadline = nil
	wantWire(t, "MeasureRequest.decide_deadline（裁定後）", ToAdminRequest(request).GetDecideDeadline(), nil)
}
