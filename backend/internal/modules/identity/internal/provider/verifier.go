package provider

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/model"
)

type AdminVerifier struct{ impl model.AdminVerifier }

func VerifierOf(impl model.AdminVerifier) *AdminVerifier { return &AdminVerifier{impl: impl} }

func (a *AdminVerifier) Configured() bool { return a != nil && a.impl != nil }

func (a *AdminVerifier) Issuer() string { return a.impl.Issuer() }

func (a *AdminVerifier) Verify(ctx context.Context, token string) (model.AdminIdentity, error) {
	return a.impl.Verify(ctx, token)
}
