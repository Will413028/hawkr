package order

import (
	"context"
	stderrors "errors"
	"fmt"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	pkgerrors "github.com/Will413028/hawkr/go-pkg/errors"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

var ErrNoDefaultPreference = stderrors.New("invoice: buyer has no default invoice preference")

var ErrPreferenceCapabilityUnavailable = stderrors.New(
	"invoice: buyer preference capability is not wired yet (GetDefault / carrier value decryption)")

type BuyerPreferenceReader interface {
	GetByID(ctx context.Context, id, buyerID int64) (domain.BuyerPreference, error)

	GetDefault(ctx context.Context, buyerID int64) (domain.BuyerPreference, error)

	OpenCarrierValue(ctx context.Context, p domain.BuyerPreference) (string, error)
}

type carrierResolution struct {
	CarrierType  codemeta.InvoiceCarrierType
	CarrierID1   string
	CarrierID2   string
	DonationCode string
	BuyerTaxID   string
	BuyerTitle   string

	OwnershipMismatch bool
}

func resolveCarrier(
	ctx context.Context,
	prefs BuyerPreferenceReader,
	mode string,
	preferenceID int64,
	buyerID int64,
	snapshotTaxID string,
	snapshotTitle string,
	snapshotDonationCode string,
) (carrierResolution, error) {
	switch mode {
	case codemeta.InvoiceCarrierSelectionModeNone.Value:
		return carrierResolution{BuyerTaxID: snapshotTaxID, BuyerTitle: snapshotTitle}, nil

	case codemeta.InvoiceCarrierSelectionModeDonation.Value:
		if snapshotDonationCode == "" {
			return carrierResolution{}, fmt.Errorf(
				"invoice: carrier mode DONATION with empty donation_code (chk_ois_donation_pair violated upstream)")
		}
		return carrierResolution{
			CarrierType:  codemeta.InvoiceCarrierTypeDonation,
			DonationCode: snapshotDonationCode,
		}, nil

	case codemeta.InvoiceCarrierSelectionModeExplicitPreference.Value:
		if preferenceID <= 0 {
			return carrierResolution{}, fmt.Errorf(
				"invoice: carrier mode EXPLICIT_PREFERENCE with empty buyer_invoice_preference_id (chk_ois_pref_pair violated upstream)")
		}
		if buyerID <= 0 {
			return carrierResolution{}, fmt.Errorf(
				"invoice: carrier mode EXPLICIT_PREFERENCE requires a buyer_id from the order (got %d)", buyerID)
		}
		pref, err := prefs.GetByID(ctx, preferenceID, buyerID)
		if err != nil {
			if isBizCode(err, bizcode.InvoiceProfileNotFound) {
				return carrierResolution{OwnershipMismatch: true}, nil
			}
			return carrierResolution{}, fmt.Errorf(
				"invoice: resolve explicit preference (id=%d buyer_id=%d): %w", preferenceID, buyerID, err)
		}
		return fromPreference(ctx, prefs, pref)

	case codemeta.InvoiceCarrierSelectionModeUseBuyerDefault.Value:
		if buyerID <= 0 {
			return carrierResolution{}, fmt.Errorf(
				"invoice: carrier mode USE_BUYER_DEFAULT requires a buyer_id from the order (got %d)", buyerID)
		}
		pref, err := prefs.GetDefault(ctx, buyerID)
		if err != nil {
			if stderrors.Is(err, ErrNoDefaultPreference) || isBizCode(err, bizcode.InvoiceProfileNotFound) {
				return carrierResolution{}, nil
			}
			return carrierResolution{}, fmt.Errorf(
				"invoice: resolve default preference (buyer_id=%d): %w", buyerID, err)
		}
		return fromPreference(ctx, prefs, pref)

	default:
		return carrierResolution{}, fmt.Errorf("invoice: unknown carrier_selection_mode %q", mode)
	}
}

func fromPreference(ctx context.Context, prefs BuyerPreferenceReader, p domain.BuyerPreference) (carrierResolution, error) {
	kind, ok := codemeta.InvoiceCarrierTypeFromValue(p.PreferenceKind)
	if !ok {
		return carrierResolution{}, fmt.Errorf(
			"invoice: preference %d has unknown preference_kind %q", p.ID, p.PreferenceKind)
	}

	switch kind.Code {
	case codemeta.InvoiceCarrierTypeTaxId.Code:
		return carrierResolution{
			CarrierType: kind,
			BuyerTaxID:  deref(p.TaxID),
			BuyerTitle:  deref(p.TaxTitle),
		}, nil

	case codemeta.InvoiceCarrierTypeDonation.Code:
		return carrierResolution{CarrierType: kind, DonationCode: deref(p.DonationCode)}, nil

	default:
		value, err := prefs.OpenCarrierValue(ctx, p)
		if err != nil {
			return carrierResolution{}, fmt.Errorf("invoice: open carrier value (preference=%d): %w", p.ID, err)
		}
		if value == "" {
			return carrierResolution{}, fmt.Errorf(
				"invoice: preference %d (%s) decrypted to an empty carrier value", p.ID, p.PreferenceKind)
		}
		return carrierResolution{CarrierType: kind, CarrierID1: value}, nil
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func isBizCode(err error, code int32) bool {
	var de *pkgerrors.DomainError
	return stderrors.As(err, &de) && int32(de.Code) == code
}

type RepoPreferenceReader struct {
	Repo domain.BuyerPreferenceRepository
}

var _ BuyerPreferenceReader = RepoPreferenceReader{}

func (r RepoPreferenceReader) GetByID(ctx context.Context, id, buyerID int64) (domain.BuyerPreference, error) {
	if r.Repo == nil {
		return domain.BuyerPreference{}, ErrPreferenceCapabilityUnavailable
	}
	return r.Repo.GetByID(ctx, id, buyerID)
}

func (r RepoPreferenceReader) GetDefault(ctx context.Context, buyerID int64) (domain.BuyerPreference, error) {
	if r.Repo == nil {
		return domain.BuyerPreference{}, ErrPreferenceCapabilityUnavailable
	}
	pref, found, err := r.Repo.GetDefault(ctx, buyerID)
	if err != nil {
		return domain.BuyerPreference{}, err
	}
	if !found {
		return domain.BuyerPreference{}, ErrNoDefaultPreference
	}
	return pref, nil
}

func (r RepoPreferenceReader) OpenCarrierValue(ctx context.Context, p domain.BuyerPreference) (string, error) {
	if p.CarrierValueCiphertext == nil {
		return "", nil
	}
	if r.Repo == nil {
		return "", ErrPreferenceCapabilityUnavailable
	}
	var plain string
	if err := r.Repo.WithDecryptedCarrierValue(ctx, p.ID, p.BuyerID, func(_, v string) error {
		plain = v
		return nil
	}); err != nil {
		return "", err
	}
	return plain, nil
}
