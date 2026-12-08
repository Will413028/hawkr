package postgres

import (
	"fmt"
	"math"

	"github.com/Will413028/hawkr/go-pkg/crypto"
	"github.com/Will413028/hawkr/invoice-service/internal/config"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"go.uber.org/fx"
)

var Module = fx.Module("repository.postgres",
	fx.Provide(NewKeyRing),

	fx.Provide(fx.Annotate(NewProviderAccountRepository, fx.As(new(domain.ProviderAccountRepository)))),
	fx.Provide(fx.Annotate(NewIssuerRepository, fx.As(new(domain.IssuerRepository)))),
	fx.Provide(fx.Annotate(NewSellerTaxProfileRepository, fx.As(new(domain.SellerTaxProfileRepository)))),
	fx.Provide(fx.Annotate(NewBuyerPreferenceRepository, fx.As(new(domain.BuyerPreferenceRepository)))),
	fx.Provide(fx.Annotate(NewIdempotencyRepository, fx.As(new(domain.IdempotencyRepository)))),
	fx.Provide(fx.Annotate(NewDocumentRepository, fx.As(new(domain.DocumentRepository)))),
	fx.Provide(fx.Annotate(NewOperationRepository, fx.As(new(domain.OperationRepository)))),
	fx.Provide(fx.Annotate(NewAdjustmentRepository, fx.As(new(domain.AdjustmentRepository)))),
	fx.Provide(fx.Annotate(NewCorrectionRequestRepository, fx.As(new(domain.CorrectionRequestRepository)))),
	fx.Provide(fx.Annotate(NewComplaintRepository, fx.As(new(domain.ComplaintRepository)))),
	fx.Provide(fx.Annotate(NewOutboxRepository, fx.As(new(domain.OutboxRepository)))),
	fx.Provide(fx.Annotate(NewInboxRepository, fx.As(new(domain.InboxRepository)))),
	fx.Provide(fx.Annotate(NewCancelledOrderRepository, fx.As(new(domain.CancelledOrderRepository)))),
	fx.Provide(fx.Annotate(NewAuditRepository, fx.As(new(domain.AuditRepository)))),
	fx.Provide(fx.Annotate(NewBusinessDayRepository, fx.As(new(domain.BusinessDayRepository)))),
	fx.Provide(fx.Annotate(NewOverviewRepository, fx.As(new(domain.OverviewRepository)))),
	fx.Provide(fx.Annotate(NewManualUnlockRepository, fx.As(new(domain.ManualUnlockRepository)))),
	fx.Provide(fx.Annotate(NewProviderCutoverRepository, fx.As(new(domain.ProviderCutoverRepository)))),
)

func NewKeyRing(cfg *config.Config, current *crypto.Cipher) (*KeyRing, error) {
	cur, err := toKeyVersion(cfg.Encryption.MasterKeyVersion, "INVOICE_ENCRYPTION_MASTER_KEY_VERSION")
	if err != nil {
		return nil, err
	}
	ring := &KeyRing{
		Current:        current,
		CurrentVersion: cur,
		LookupHMACKey:  cfg.Encryption.LookupHMACKey,
	}
	if cfg.Encryption.PrevMasterKey != "" {
		prev, err := crypto.New(cfg.Encryption.PrevMasterKey)
		if err != nil {
			return nil, fmt.Errorf("invoice: prev master key: %w", err)
		}
		prevVer, err := toKeyVersion(cfg.Encryption.PrevMasterKeyVer, "INVOICE_ENCRYPTION_MASTER_KEY_PREV_VERSION")
		if err != nil {
			return nil, err
		}
		ring.Prev = prev
		ring.PrevVersion = prevVer
	}
	if ring.LookupHMACKey == "" {
		return nil, fmt.Errorf("invoice: INVOICE_LOOKUP_HMAC_KEY is empty (fail-closed)")
	}
	return ring, nil
}

func toKeyVersion(v int, envName string) (int16, error) {
	if v < 1 || v > math.MaxInt16 {
		return 0, fmt.Errorf("invoice: %s must be within 1..%d (credential_key_version is smallint), got %d", envName, math.MaxInt16, v)
	}
	return int16(v), nil
}

type RepositorySet struct {
	fx.In

	ProviderAccount   domain.ProviderAccountRepository
	Issuer            domain.IssuerRepository
	SellerTaxProfile  domain.SellerTaxProfileRepository
	BuyerPreference   domain.BuyerPreferenceRepository
	Document          domain.DocumentRepository
	Operation         domain.OperationRepository
	Adjustment        domain.AdjustmentRepository
	CorrectionRequest domain.CorrectionRequestRepository
	Complaint         domain.ComplaintRepository
	Outbox            domain.OutboxRepository
	Inbox             domain.InboxRepository
	CancelledOrder    domain.CancelledOrderRepository
	Audit             domain.AuditRepository
	BusinessDay       domain.BusinessDayRepository
	Overview          domain.OverviewRepository
	ManualUnlock      domain.ManualUnlockRepository
	ProviderCutover   domain.ProviderCutoverRepository
}
