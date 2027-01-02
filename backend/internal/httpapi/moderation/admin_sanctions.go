package moderation

import (
	"context"
	"maps"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"google.golang.org/genproto/googleapis/type/date"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
)

type Sanctions interface {
	CreateAuthorityOrder(context.Context, moderation.CreateAuthorityOrderInput) (moderation.CreateAuthorityOrderResult, error)
	AuthorityOrders(context.Context, moderation.AuthorityOrderListInput) (moderation.AdminAuthorityOrderPage, error)
	AuthorityOrder(ctx context.Context, id ids.AuthorityOrderID) (moderation.AdminAuthorityOrder, error)
	CompleteAuthorityOrder(context.Context, moderation.CompleteAuthorityOrderInput) (moderation.AdminAuthorityOrder, error)
	ExtendAuthorityOrderHold(context.Context, moderation.ExtendAuthorityOrderHoldInput) (moderation.AdminAuthorityOrder, error)
	RecordAuthorityTargetNotice(context.Context, moderation.RecordAuthorityTargetNoticeInput) (moderation.AdminAuthorityOrder, error)
	RevokeAuthorityOrder(context.Context, moderation.RevokeAuthorityOrderInput) (moderation.RevokeAuthorityOrderResult, error)
	CreateMeasure(context.Context, moderation.CreateMeasureInput) (moderation.CreateMeasureResult, error)
	CreateBuyerMeasure(context.Context, moderation.CreateBuyerMeasureInput) (moderation.CreateBuyerMeasureResult, error)
	Measure(ctx context.Context, measureID ids.MeasureID) (moderation.Measure, error)
	GetMatchReview(ctx context.Context, reviewID ids.MatchReviewID) (moderation.MatchReview, error)
	TakedownImages(context.Context, contentkind.ContentRef) (contentaction.CurrentContent, error)
	SameImageSamples(context.Context, moderation.SameImageSubject) ([]moderation.SameImageSample, error)
	SampleCorrections(context.Context, ids.MeasureID) ([]moderation.SampleCorrection, error)
	ReviewSampleCorrections(context.Context, ids.MatchReviewID) ([]moderation.SampleCorrection, error)
	ViolatingImagesCleared(context.Context, ids.MeasureID) (bool, error)
	ReactivateSamples(context.Context, moderation.ReactivateSamplesInput) (moderation.SampleCorrection, error)
	CorrectionStats(context.Context, time.Time, time.Time) (moderation.CorrectionStats, error)
	PriorClearanceTimes(context.Context, ids.StoreID, []contentaction.ImagePrint) (map[ids.AssetID]time.Time, error)
	ClearedSnapshotImages(context.Context, contentkind.EvidenceSnapshotRef, contentkind.ContentRef, ids.StoreID) (map[ids.AssetID]time.Time, error)
	ResolveMatchReview(context.Context, moderation.ResolveMatchReviewInput) (moderation.ResolveMatchReviewResult, error)
	CurrentMeasure(ctx context.Context, measureID ids.MeasureID) (moderation.Measure, error)
	AdminMeasures(context.Context, moderation.AdminMeasureListInput) (moderation.MeasurePage, error)
	EnforcedBuyers(context.Context, moderation.EnforcedBuyerFilter, *moderation.EnforcedBuyerCursor, int32) (moderation.EnforcedBuyerPage, error)
	UpdateMeasure(context.Context, moderation.UpdateMeasureInput) (moderation.Measure, error)
	EndMeasure(context.Context, moderation.EndMeasureInput) (moderation.Measure, error)
	RevokeMeasure(context.Context, moderation.RevokeMeasureInput) (moderation.Measure, error)
	ScheduleMeasureReview(context.Context, moderation.ScheduleReviewInput) (moderation.Measure, error)
	MarkLinkedAccountReviewed(context.Context, moderation.MarkLinkedAccountReviewedInput) error
	DecideAppeal(context.Context, moderation.DecideAppealInput) (moderation.DecideAppealResult, error)
	DecideRemediation(context.Context, moderation.DecideRemediationInput) (moderation.Measure, error)
	CreateMeasureNote(context.Context, moderation.CreateMeasureNoteInput) (moderation.GovernanceNote, error)
	MeasureNotes(context.Context, moderation.MeasureNoteListInput) (moderation.NotePage, error)
	Violation(ctx context.Context, violationID uuid.UUID) (moderation.Violation, error)
	AdminViolations(context.Context, moderation.ViolationListInput) (moderation.ViolationPage, error)
}

type ContentOwners interface {
	ContentOwner(ctx context.Context, t social.Target) (social.ContentOwner, error)
}

var (
	createMeasureNotePaths = rpc.FieldPaths{"Body": "note.body"}
	createWarningPaths     = createMeasurePaths(violationPaths("Violation", "warning.violation"))
	createSuspensionPaths  = createMeasurePaths(violationPaths("Violation", "suspension.violation"), rpc.FieldPaths{"Risk.Ground": "suspension.risk.ground", "EndsAt": "suspension.end_time", "ReviewBy": "suspension.review_by"})
	createTerminationPaths = createMeasurePaths(violationPaths("Termination.Violation", "termination.violation"), rpc.FieldPaths{
		"Termination": "termination", "Termination.Ground": "termination.ground", "Termination.SourceMeasureID": "termination.source_measure_id",
	})
	createBuyerWarningPaths     = createBuyerMeasurePaths("warning")
	createBuyerRestrictionPaths = createBuyerMeasurePaths("restriction")
	createBuyerSuspensionPaths  = createBuyerMeasurePaths("suspension")
	createTakedownPaths         = createMeasurePaths(violationPaths("Violation", "content_takedown.violation"), rpc.FieldPaths{
		"Takedown": "content_takedown", "Takedown.Contents": "content_takedown.contents", "Takedown.Contents[]": "content_takedown.contents[]",
		"Takedown.Contents[].Images": "content_takedown.contents[].violating_images", "Takedown.Contents[].SeenIdentity": "content_takedown.contents[].content_identity",
	})
	updateMeasurePaths      = rpc.FieldPaths{"Statement": "measure.statement", "EndsAt": "measure.end_time", "ExpectedVersion": "measure.etag"}
	endMeasurePaths         = rpc.FieldPaths{"ExpectedVersion": "etag"}
	revokeMeasurePaths      = rpc.FieldPaths{"ExpectedVersion": "etag", "Reason": "reason", "RevokeFindings": "revoke_findings", "Correction": "correction", "Correction.Reason": "correction.reason", "Correction.SeenSampleIDs": "correction.seen_sample_ids"}
	scheduleReviewPaths     = rpc.FieldPaths{"ExpectedVersion": "etag"}
	decideAppealPaths       = rpc.FieldPaths{"Outcome": "decision", "ExpectedVersion": "etag", "RequestID": "request_id", "Correction": "correction", "Correction.Reason": "correction.reason", "Correction.SeenSampleIDs": "correction.seen_sample_ids"}
	decideRemediationPaths  = rpc.FieldPaths{"Outcome": "decision", "ExpectedVersion": "etag"}
	resolveMatchReviewPaths = rpc.FieldPaths{"ExpectedVersion": "etag", "Decision": "decision", "Category": "category", "Severity": "severity", "Statement": "statement", "Note": "note", "Images": "violating_images", "SeenSnapshotID": "snapshot_id", "Takedown.Contents[].Images": "violating_images", "Correction": "correction", "Correction.Reason": "correction.reason", "Correction.SeenSampleIDs": "correction.seen_sample_ids"}
	listMeasuresPaths       = rpc.FieldPaths{}
	listViolationsPaths     = rpc.FieldPaths{}
)

func civilDate(d *date.Date) *time.Time {
	if d == nil {
		return nil
	}
	t := time.Date(int(d.GetYear()), time.Month(d.GetMonth()), int(d.GetDay()), 0, 0, 0, 0, time.UTC)
	if t.Year() != int(d.GetYear()) || int(t.Month()) != int(d.GetMonth()) || t.Day() != int(d.GetDay()) || d.GetYear() < 1 {
		return &time.Time{}
	}
	return &t
}

func createMeasurePaths(parts ...rpc.FieldPaths) rpc.FieldPaths {
	out := rpc.FieldPaths{"RequestID": "request_id", "StoreID": "store_id", "Statement": "statement", "Note": "note", "CaseID": "case_id", "SourceAuthorityOrderID": "source_authority_order_id"}
	for _, p := range parts {
		maps.Copy(out, p)
	}
	return out
}

func createBuyerMeasurePaths(kind string) rpc.FieldPaths {
	out := rpc.FieldPaths{
		"RequestID": "request_id", "BuyerID": "buyer_id", "Statement": "statement", "CaseID": "case_id", "Kind": "buyer",
		"Category": "buyer.category", "Severity": "buyer.severity",
	}
	if kind != "warning" {
		out["EndsAt"] = "buyer." + kind + ".end_time"
	}
	return out
}

func violationPaths(domain, proto string) rpc.FieldPaths {
	return rpc.FieldPaths{
		domain:                                        proto,
		domain + ".CitedFindingIDs[]":                 proto + ".cited_finding_ids[]",
		domain + ".Finding.Category":                  proto + ".finding.category",
		domain + ".Finding.Severity":                  proto + ".finding.severity",
		domain + ".Finding.SourceAuthorityOrderIDs[]": proto + ".finding.source_authority_order_ids[]",
	}
}
