package kyc

import (
	"context"
	"errors"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
)

type Fingerprints struct{ mac *seal.MAC }

func NewFingerprints(mac *seal.MAC) *Fingerprints {
	if mac == nil {
		panic("kyc: Fingerprints requires a MAC keyring")
	}
	return &Fingerprints{mac: mac}
}

func (f *Fingerprints) RecordBankFingerprints(ctx context.Context, q *store.Queries, storeID ids.StoreID, provider string, fingerprints []string, now time.Time) error {
	if provider == "" {
		return errors.New("kyc：寫入銀行帳號 fingerprint 需要 provider")
	}
	for _, fp := range fingerprints {
		if fp == "" {
			return errors.New("kyc：銀行帳號 fingerprint 不能是空字串")
		}
		for _, h := range f.mac.SumAll(model.BankFingerprintInput(provider, fp)) {
			if err := q.InsertAccountIdentityHash(ctx, store.InsertAccountIdentityHashParams{
				StoreID: storeID, Field: fieldBankFingerprint, KeyID: h.KeyID, Hash: h.Sum, CreatedAt: now,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}
