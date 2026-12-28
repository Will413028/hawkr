package intake

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

func (s *Service) OnTerminationTookEffect(ctx context.Context, e moderation.TerminationTookEffect) error {
	return s.Accept(ctx, "store_suspended", registry.StoreSuspendedParams{StoreID: e.StoreID, MeasureID: e.MeasureID, OccurredAt: e.OccurredAt, AppealDeadline: e.AppealDeadline})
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
	return s.Accept(ctx, "store_measure_ended", registry.StoreMeasureStateParams{StoreID: e.StoreID, MeasureID: e.MeasureID, OccurredAt: e.OccurredAt, StoreSuspension: string(e.Suspension)})
}

func (s *Service) OnMeasureRevoked(ctx context.Context, e moderation.MeasureRevoked) error {
	if !measureRevokedNotified(e) {
		return nil
	}
	return s.Accept(ctx, "store_measure_revoked", registry.StoreMeasureStateParams{StoreID: e.StoreID, MeasureID: e.MeasureID, OccurredAt: e.OccurredAt, StoreSuspension: string(e.Suspension)})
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

func (s *Service) OnReportMarkedInsufficient(ctx context.Context, e moderation.ReportMarkedInsufficient) error {
	name, err := reporterNotice(e.ReportID, e.ReporterBuyerID, e.ReporterStoreID, "report_insufficient", "store_report_insufficient")
	if err != nil {
		return err
	}
	return s.Accept(ctx, name, registry.ReportSubmissionParams{
		ReportID: e.ReportID, SubmissionSeq: e.SubmissionSeq, BuyerID: e.ReporterBuyerID, StoreID: e.ReporterStoreID, OccurredAt: e.OccurredAt,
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
	name, params, err := buyerMeasureCreatedIntent(e)
	if err != nil {
		return err
	}
	return s.Accept(ctx, name, params)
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
	name, params, err := buyerMeasureEndedIntent(e)
	if err != nil {
		return err
	}
	return s.Accept(ctx, name, params)
}
