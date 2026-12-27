package moderation

import (
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/buyermeasure"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
)

type AuthorityOrderTargetEventError = sanction.AuthorityOrderTargetEventError

type StoreReportReceived = sanction.StoreReportReceived

type ReportResolved = sanction.ReportResolved

type CaseInquiryCreated = sanction.CaseInquiryCreated

type MeasureCreated = sanction.MeasureCreated

type MeasureRevised = sanction.MeasureRevised

type MeasureEnded = sanction.MeasureEnded

type MeasureRevoked = sanction.MeasureRevoked

type MeasureRequestSubmitted = sanction.MeasureRequestSubmitted

type MeasureRequestDecided = sanction.MeasureRequestDecided

type MeasureRequestClosed = sanction.MeasureRequestClosed

type BuyerMeasureCreated = buyermeasure.BuyerMeasureCreated

type BuyerMeasureRevised = buyermeasure.BuyerMeasureRevised

type BuyerMeasureEnded = buyermeasure.BuyerMeasureEnded

type EnforcementAppealDecided = buyermeasure.EnforcementAppealDecided
