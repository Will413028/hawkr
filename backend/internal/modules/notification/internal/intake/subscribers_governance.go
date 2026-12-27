package intake

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
)

func (s *Service) OnStoreSuspended(ctx context.Context, e seller.StoreSuspended) error {
	return s.Accept(ctx, "store_suspended", registry.StoreSuspendedParams{StoreID: e.StoreID, SuspensionID: e.SuspensionID, OccurredAt: e.OccurredAt})
}

func (s *Service) OnStoreUnsuspended(ctx context.Context, e seller.StoreUnsuspended) error {
	return s.Accept(ctx, "store_unsuspended", registry.StoreUnsuspendedParams{StoreID: e.StoreID, SuspensionID: e.SuspensionID, OccurredAt: e.OccurredAt})
}

func (s *Service) OnMeasureCreated(ctx context.Context, e moderation.MeasureCreated) error {
	name, params, ok := measureCreatedIntent(e)
	if !ok {
		return nil
	}
	return s.Accept(ctx, name, params)
}

func (s *Service) OnMeasureRevised(ctx context.Context, e moderation.MeasureRevised) error {
	return s.Accept(ctx, "store_measure_revised", registry.StoreMeasureRevisedParams{StoreID: e.StoreID, MeasureID: e.MeasureID, Revision: e.Revision, OccurredAt: e.OccurredAt})
}

func (s *Service) OnMeasureEnded(ctx context.Context, e moderation.MeasureEnded) error {
	if !measureEndedNotified(e) {
		return nil
	}
	return s.Accept(ctx, "store_measure_ended", registry.StoreMeasureStateParams{StoreID: e.StoreID, MeasureID: e.MeasureID, OccurredAt: e.OccurredAt})
}

func (s *Service) OnMeasureRevoked(ctx context.Context, e moderation.MeasureRevoked) error {
	if !measureRevokedNotified(e) {
		return nil
	}
	return s.Accept(ctx, "store_measure_revoked", registry.StoreMeasureStateParams{StoreID: e.StoreID, MeasureID: e.MeasureID, OccurredAt: e.OccurredAt})
}

func (s *Service) OnMeasureRequestDecided(ctx context.Context, e moderation.MeasureRequestDecided) error {
	name, params, err := requestDecidedIntent(e)
	if err != nil {
		return err
	}
	return s.Accept(ctx, name, params)
}

func (s *Service) OnKYCApproved(ctx context.Context, e seller.KYCApproved) error {
	return s.Accept(ctx, "kyc_approved", registry.KYCDecisionParams{StoreID: e.StoreID, ApplicationID: e.ApplicationID, OccurredAt: e.OccurredAt})
}

func (s *Service) OnKYCRejected(ctx context.Context, e seller.KYCRejected) error {
	return s.Accept(ctx, "kyc_rejected", registry.KYCDecisionParams{StoreID: e.StoreID, ApplicationID: e.ApplicationID, OccurredAt: e.OccurredAt})
}

func (s *Service) OnCaseInquiryCreated(ctx context.Context, e moderation.CaseInquiryCreated) error {
	return s.Accept(ctx, "store_case_inquiry", registry.StoreCaseInquiryParams{
		StoreID: e.StoreID, InquiryID: e.InquiryID, Kind: string(e.Kind), DueAt: e.DueAt, OccurredAt: e.OccurredAt,
	})
}

func (s *Service) OnAccountDeletionPending(ctx context.Context, e offboarding.StoreDeletionPending) error {
	return s.Accept(ctx, "store_deletion_requested", registry.StoreDeletionRequestedParams{StoreID: e.StoreID, EventID: e.EventID, OccurredAt: e.OccurredAt})
}

func (s *Service) OnStoreClosed(ctx context.Context, e seller.StoreClosed) error {
	return s.Accept(ctx, "store_closed", registry.StoreClosedParams{AccountID: e.AccountID, StoreID: e.StoreID, EventID: e.EventID, OccurredAt: e.OccurredAt})
}

func (s *Service) OnStoreResumed(ctx context.Context, e seller.StoreResumed) error {
	return s.Accept(ctx, "store_resumed", registry.StoreResumedParams{StoreID: e.StoreID, EventID: e.EventID, OccurredAt: e.OccurredAt})
}

func (s *Service) OnStoreReopened(ctx context.Context, e seller.StoreReopened) error {
	return s.Accept(ctx, "store_resumed", registry.StoreResumedParams{StoreID: e.StoreID, EventID: e.EventID, OccurredAt: e.OccurredAt})
}

func (s *Service) OnBuyerDeletionRequested(ctx context.Context, e buyer.BuyerDeletionRequested) error {
	return s.Accept(ctx, "buyer_deletion_requested", registry.BuyerDeletionRequestedParams{BuyerID: e.BuyerID, EventID: e.EventID, OccurredAt: e.OccurredAt})
}

func (s *Service) OnSellerReportReceived(ctx context.Context, e moderation.StoreReportReceived) error {
	return s.Accept(ctx, "report_received", registry.ReportReceivedParams{
		ReportSource: registry.ReportSourceSeller, ReportID: e.ReportID, SupplementID: e.SupplementID, BuyerID: e.ReporterBuyerID, OccurredAt: e.OccurredAt,
	})
}

func (s *Service) OnSellerReportResolved(ctx context.Context, e moderation.ReportResolved) error {
	return s.Accept(ctx, "seller_report_resolved", registry.SellerReportResolvedParams{
		ReportID: e.ReportID, BuyerID: e.ReporterBuyerID, Outcome: string(e.Outcome), OccurredAt: e.OccurredAt,
	})
}

func (s *Service) OnModerationReportReceived(ctx context.Context, e moderation.ReportReceived) error {
	name, params, err := moderationReportReceivedIntent(e)
	if err != nil {
		return err
	}
	return s.Accept(ctx, name, params)
}

func (s *Service) OnCaseClosed(ctx context.Context, e moderation.CaseClosedEvent) error {
	for _, parent := range registry.ModerationCaseClosedParents {
		if err := s.Accept(ctx, parent, registry.ModerationCaseClosedParams{CaseID: e.CaseID, Outcome: string(e.Outcome), OccurredAt: e.OccurredAt}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) OnContentHidden(ctx context.Context, e social.ContentHidden) error {
	buyerID, ok := socialAuthorBuyer(e.Author)
	if !ok {
		return nil
	}
	return s.Accept(ctx, "content_hidden", registry.ContentHiddenParams{
		SanctionID: e.SanctionID, BuyerID: buyerID, Source: registry.ContentSourceSocial, Category: e.Category, EnforcementID: e.EnforcementID, AppealDeadline: e.AppealDeadline, OccurredAt: e.OccurredAt,
	})
}

func (s *Service) OnContentRestored(ctx context.Context, e social.ContentRestored) error {
	buyerID, ok := socialAuthorBuyer(e.Author)
	if !ok || !contentRestoredNotified(e.Cause) {
		return nil
	}
	return s.Accept(ctx, "content_restored", registry.ContentRestoredParams{SanctionID: e.SanctionID, EnforcementID: e.EnforcementID, BuyerID: buyerID, Source: registry.ContentSourceSocial, OccurredAt: e.OccurredAt})
}

func (s *Service) OnReviewHidden(ctx context.Context, e review.ReviewHidden) error {
	return s.Accept(ctx, "content_hidden", registry.ContentHiddenParams{
		SanctionID: e.SanctionID, BuyerID: e.BuyerID, Source: registry.ContentSourceReview, Category: e.Category, EnforcementID: e.EnforcementID, AppealDeadline: e.AppealDeadline, OccurredAt: e.OccurredAt,
	})
}

func (s *Service) OnReviewRestored(ctx context.Context, e review.ReviewRestored) error {
	if !contentRestoredNotified(e.Cause) {
		return nil
	}
	return s.Accept(ctx, "content_restored", registry.ContentRestoredParams{SanctionID: e.SanctionID, EnforcementID: e.EnforcementID, BuyerID: e.BuyerID, Source: registry.ContentSourceReview, OccurredAt: e.OccurredAt})
}

func (s *Service) OnMessageHidden(ctx context.Context, e im.MessageHidden) error {
	buyerID, ok := messageAuthorBuyer(e.AuthorKind, e.AuthorID)
	if !ok {
		return nil
	}
	return s.Accept(ctx, "content_hidden", registry.ContentHiddenParams{
		SanctionID: e.SanctionID, BuyerID: buyerID, Source: registry.ContentSourceMessage, Category: e.Category, EnforcementID: e.EnforcementID, AppealDeadline: e.AppealDeadline, OccurredAt: e.OccurredAt,
	})
}

func (s *Service) OnMessageRestored(ctx context.Context, e im.MessageRestored) error {
	buyerID, ok := messageAuthorBuyer(e.AuthorKind, e.AuthorID)
	if !ok || !contentRestoredNotified(e.Cause) {
		return nil
	}
	return s.Accept(ctx, "content_restored", registry.ContentRestoredParams{SanctionID: e.SanctionID, EnforcementID: e.EnforcementID, BuyerID: buyerID, Source: registry.ContentSourceMessage, OccurredAt: e.OccurredAt})
}

func (s *Service) OnPayoutAccountChanged(ctx context.Context, e payment.PayoutAccountChanged) error {
	if !e.FirstActivation {
		return nil
	}
	return s.Accept(ctx, "payout_account_activated", registry.PayoutAccountActivatedParams{StoreID: e.StoreID, OccurredAt: e.OccurredAt})
}

func (s *Service) OnPayoutDeadlineApproaching(ctx context.Context, e payment.PayoutDeadlineApproaching) error {
	return s.Accept(ctx, "payout_account_deadline", registry.PayoutAccountDeadlineParams{
		StoreID: e.StoreID, Deadline: e.Deadline, Tier: string(e.Tier), OccurredAt: e.OccurredAt,
	})
}

func (s *Service) OnRfqPublished(ctx context.Context, e procurement.RfqPublished) error {
	for _, invite := range e.Invites {
		if err := s.Accept(ctx, "rfq_invited", registry.RfqInvitedParams{
			StoreID: invite.StoreID, PublicationID: e.PublicationID, InviteID: invite.InviteID, OccurredAt: e.PublishedAt,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) OnDelegationSessionEnded(ctx context.Context, e delegation.SessionEnded) error {
	return s.Accept(ctx, "delegation_session_ended", registry.DelegationSessionEndedParams{
		StoreID: e.StoreID, SessionID: e.SessionID, Reason: string(e.Reason), EndKind: delegationEndKind(e.EndReason),
		ReadCount: e.ReadCount, ChangeCount: e.ChangeCount, RevealCount: e.RevealCount, OccurredAt: e.OccurredAt,
	})
}

func (s *Service) OnEnforcementAppealDecided(ctx context.Context, e moderation.EnforcementAppealDecided) error {
	return s.Accept(ctx, "enforcement_appeal_decided", registry.EnforcementAppealDecidedParams{
		AccountID: e.AccountID, RequestID: e.RequestID, EnforcementID: e.EnforcementID, Outcome: string(e.Outcome), OtherActive: e.OtherActive, OccurredAt: e.OccurredAt,
	})
}

func (s *Service) OnBuyerMeasureCreated(ctx context.Context, e moderation.BuyerMeasureCreated) error {
	return s.Accept(ctx, "buyer_measure_issued", registry.BuyerMeasureIssuedParams{
		AppealDeadline: e.AppealDeadline,
		AccountID:      e.AccountID, MeasureID: e.MeasureID, Kind: string(e.Kind), Category: e.Category, EndsAt: e.EndsAt, OtherActive: e.OtherActive, OccurredAt: e.OccurredAt,
	})
}

func (s *Service) OnBuyerMeasureRevised(ctx context.Context, e moderation.BuyerMeasureRevised) error {
	return s.Accept(ctx, "buyer_measure_revised", registry.BuyerMeasureRevisedParams{
		AppealDeadline: e.AppealDeadline,
		AccountID:      e.AccountID, MeasureID: e.MeasureID, Kind: string(e.Kind), Revision: e.Revision, EndsAt: e.EndsAt, OtherActive: e.OtherActive, OccurredAt: e.OccurredAt,
	})
}

func (s *Service) OnBuyerMeasureEnded(ctx context.Context, e moderation.BuyerMeasureEnded) error {
	if !buyerMeasureEndedNotified(e) {
		return nil
	}
	return s.Accept(ctx, "buyer_measure_ended", registry.BuyerMeasureEndedParams{
		AppealDeadline: e.AppealDeadline,
		AccountID:      e.AccountID, MeasureID: e.MeasureID, Kind: string(e.Kind), Cause: string(e.Cause), OtherActive: e.OtherActive, OccurredAt: e.OccurredAt,
	})
}
