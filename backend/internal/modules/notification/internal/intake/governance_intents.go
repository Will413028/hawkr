package intake

import (
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
)

func measureCreatedIntent(e moderation.MeasureCreated) (name string, params any, ok bool) {
	switch e.Kind {
	case moderation.MeasureSuspension:
		return "store_suspended", registry.StoreSuspendedParams{StoreID: e.StoreID, MeasureID: e.MeasureID, OccurredAt: e.OccurredAt, AppealDeadline: &e.AppealDeadline}, true
	case moderation.MeasureBuyerRestriction, moderation.MeasureAccountSuspension:
		return "", nil, false
	case moderation.MeasureContentTakedown:
		return "store_content_taken_down", registry.StoreContentTakenDownParams{
			StoreID: e.StoreID, MeasureID: e.MeasureID, ItemCount: len(e.Contents), OccurredAt: e.OccurredAt, AppealDeadline: &e.AppealDeadline,
		}, true
	case moderation.MeasureWarning, moderation.MeasureTermination:
		return "store_measure_issued", registry.StoreMeasureIssuedParams{
			StoreID: e.StoreID, MeasureID: e.MeasureID, Kind: string(e.Kind), OccurredAt: e.OccurredAt, StartsAt: &e.StartsAt, AppealDeadline: &e.AppealDeadline,
		}, true
	}
	return "", nil, false
}

func requestDecidedIntent(e moderation.MeasureRequestDecided) (name string, params any, err error) {
	if e.Outcome != moderation.RequestAccepted && e.Outcome != moderation.RequestRejected {
		return "", nil, fmt.Errorf("措施請求的裁定 %q（種類 %q）沒有對應的通知型別", e.Outcome, e.Kind)
	}
	return "store_measure_request_decided", registry.StoreMeasureRequestDecidedParams{
		StoreID: e.StoreID, MeasureID: e.MeasureID, RequestID: e.RequestID, RequestKind: string(e.Kind), Outcome: string(e.Outcome), OccurredAt: e.OccurredAt,
		StoreSuspension: string(e.Suspension),
	}, nil
}

func measureRevokedNotified(e moderation.MeasureRevoked) bool {
	return e.Reason != moderation.RevokeAppealAccepted
}

func buyerMeasureEndedNotified(e moderation.BuyerMeasureEnded) bool {
	if e.Kind == moderation.BuyerContentTakedown && !e.ContentVisible {
		return false
	}
	return e.Cause != moderation.BuyerMeasureAccountClosed && e.Reason != moderation.RevokeAppealAccepted
}

func buyerMeasureCreatedIntent(e moderation.BuyerMeasureCreated) (name string, params any, err error) {
	if e.Kind != moderation.BuyerContentTakedown {
		return "buyer_measure_issued", registry.BuyerMeasureIssuedParams{
			AppealDeadline: e.AppealDeadline,
			AccountID:      e.AccountID, MeasureID: e.MeasureID, Kind: string(e.Kind), Category: e.Category, EndsAt: e.EndsAt, OtherActive: e.OtherActive, OccurredAt: e.OccurredAt,
		}, nil
	}
	source, err := contentSource(e.ContentKind)
	if err != nil {
		return "", nil, err
	}
	return "content_hidden", registry.ContentHiddenParams{
		SanctionID: e.MeasureID, EnforcementID: e.MeasureID, BuyerID: e.BuyerID, Source: source, Category: e.Category, AppealDeadline: *e.AppealDeadline, OccurredAt: e.OccurredAt,
	}, nil
}

func buyerMeasureEndedIntent(e moderation.BuyerMeasureEnded) (name string, params any, err error) {
	if e.Kind != moderation.BuyerContentTakedown {
		return "buyer_measure_ended", registry.BuyerMeasureEndedParams{
			AppealDeadline: e.AppealDeadline,
			AccountID:      e.AccountID, MeasureID: e.MeasureID, Kind: string(e.Kind), Cause: string(e.Cause), OtherActive: e.OtherActive, OccurredAt: e.OccurredAt,
		}, nil
	}
	source, err := contentSource(e.ContentKind)
	if err != nil {
		return "", nil, err
	}
	return "content_restored", registry.ContentRestoredParams{
		SanctionID: e.MeasureID, EnforcementID: e.MeasureID, BuyerID: e.BuyerID, Source: source, OccurredAt: e.OccurredAt,
	}, nil
}

func contentSource(kind contentkind.Kind) (string, error) {
	switch kind {
	case contentkind.Comment, contentkind.ForumEntry:
		return registry.ContentSourceSocial, nil
	case contentkind.Review:
		return registry.ContentSourceReview, nil
	case contentkind.ChatMessage:
		return registry.ContentSourceMessage, nil
	case contentkind.Post, contentkind.ReviewReply, contentkind.Product, contentkind.Buyer, contentkind.Store:
	}
	return "", fmt.Errorf("notification：買家沒有這種內容：%q", kind)
}

func measureEndedNotified(e moderation.MeasureEnded) bool {
	return e.RequestID == uuid.UUID{}
}

func moderationReportReceivedIntent(e moderation.ReportReceived) (name string, params any, err error) {
	name, err = reporterNotice(e.ReportID, e.ReporterBuyerID, e.ReporterStoreID, "report_received", "store_report_received")
	if err != nil {
		return "", nil, err
	}
	return name, registry.ReportSubmissionParams{
		ReportID: e.ReportID, SubmissionSeq: e.SubmissionSeq, BuyerID: e.ReporterBuyerID, StoreID: e.ReporterStoreID, OccurredAt: e.OccurredAt,
	}, nil
}

func reporterNotice(reportID uuid.UUID, buyerID, storeID int64, buyerName, storeName string) (string, error) {
	switch {
	case buyerID > 0 && storeID == 0:
		return buyerName, nil
	case storeID > 0 && buyerID == 0:
		return storeName, nil
	}
	return "", fmt.Errorf("moderation 檢舉 %s 的檢舉人要恰好有買家或店家一個（%d、%d）", reportID, buyerID, storeID)
}

func delegationEndKind(r delegation.EndReason) string {
	switch {
	case r.Revokes():
		return registry.DelegationEndKindRevoked
	case r == delegation.EndExpired || r == delegation.EndIdleExpired:
		return registry.DelegationEndKindExpired
	}
	return registry.DelegationEndKindEnded
}
