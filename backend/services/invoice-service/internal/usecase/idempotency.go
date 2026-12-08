package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/Will413028/hawkr/invoice-service/internal/domain"
)

const (
	IdemScopeBuyerProfileCreate = "BUYER_INVOICE_PROFILE_CREATE"
)

var ErrIdempotencyKeyReused = errors.New("invoice: idempotency key reused with a different request body")

type IdempotencyOutcome struct {
	FirstTime bool

	ResultRef int64
}

func RequestFingerprint(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))
	return hex.EncodeToString(sum[:])
}

func ClaimIdempotency(ctx context.Context, repo domain.IdempotencyRepository,
	in domain.ClaimIdempotency) (IdempotencyOutcome, error) {
	if repo == nil || strings.TrimSpace(in.Key) == "" {
		return IdempotencyOutcome{FirstTime: true}, nil
	}
	rec, claimed, err := repo.Claim(ctx, in)
	if err != nil {
		return IdempotencyOutcome{}, err
	}
	if claimed {
		return IdempotencyOutcome{FirstTime: true}, nil
	}
	if rec.RequestHash != in.RequestHash {
		return IdempotencyOutcome{}, ErrIdempotencyKeyReused
	}
	if rec.ResultRef == nil {
		return IdempotencyOutcome{FirstTime: true}, nil
	}
	return IdempotencyOutcome{ResultRef: *rec.ResultRef}, nil
}
