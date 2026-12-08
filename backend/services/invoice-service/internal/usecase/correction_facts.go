package usecase

import (
	"context"
	"fmt"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"go.uber.org/zap"

	"github.com/Will413028/hawkr/invoice-service/internal/client/amego"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

type TrackLister interface {
	ListTracks(ctx context.Context, c amego.Credential, year, period int) ([]amego.Track, error)
}

type CorrectionFactsInput struct {
	Document domain.Document

	OpenOperationID int64

	ProviderStatus string

	Credential amego.Credential
}

func (u *Correction) GatherCorrectionFacts(
	ctx context.Context, tracks TrackLister, in CorrectionFactsInput,
) (CorrectionFacts, error) {
	now := u.now()
	doc := in.Document

	reported := domain.ReportedStatusUnknown
	withinVoid := false
	if doc.TaxPeriodCode != nil {
		var err error
		reported, err = domain.ReportedStatus(*doc.TaxPeriodCode, now)
		if err != nil {
			return CorrectionFacts{}, fmt.Errorf("invoice: reported status: %w", err)
		}
		withinVoid, err = domain.WithinVoidWindow(*doc.TaxPeriodCode, now)
		if err != nil {
			return CorrectionFacts{}, fmt.Errorf("invoice: void window: %w", err)
		}
	}

	adjustments, err := u.adjustments.ListByDocument(ctx, doc.ID)
	if err != nil {
		return CorrectionFacts{}, fmt.Errorf("invoice: list adjustments: %w", err)
	}
	noAllowance := true
	for _, a := range adjustments {
		if a.AdjustmentType == codemeta.InvoiceAdjustmentTypeAllowance.Value {
			noAllowance = false
			break
		}
	}

	facts := CorrectionFacts{
		DocumentStatus:      doc.Status,
		OperationOpen:       in.OpenOperationID != 0,
		AlreadyReported:     reported != domain.ReportedStatusNotReported,
		WithinVoidDeadline:  withinVoid,
		NoExistingAllowance: noAllowance,
		ProviderAvailable:   in.ProviderStatus == codemeta.InvoiceProviderAccountStatusActive.Value,
		CarrierValid:        true,
		TrackSufficient:     true,
	}

	if doc.Status != codemeta.InvoiceDocumentStatusIssued.Value {
		return facts, nil
	}

	facts.TrackSufficient = u.hasSpareTrack(ctx, tracks, in.Credential, now)
	return facts, nil
}

func (u *Correction) hasSpareTrack(
	ctx context.Context, tracks TrackLister, cred amego.Credential, now time.Time,
) bool {
	year, period := domain.AmegoPeriod(now)
	list, err := tracks.ListTracks(ctx, cred, year, period)
	if err != nil {
		u.log.Warn("invoice.correction.track_probe_failed",
			zap.Error(err), zap.String("reason", "fail-closed：當成字軌不足而婉拒"))
		return false
	}
	for _, t := range list {
		if remainingNumbers(t) > 0 && t.Status != 3 && t.Status != 9 {
			return true
		}
	}
	return false
}
