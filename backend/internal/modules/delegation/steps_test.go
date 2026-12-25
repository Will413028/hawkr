package delegation

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
)

func runDelegatedRead(m *Module, ctx context.Context, c DelegatedCaller, resourceID string, read func(ctx context.Context, st seller.Store) error) error {
	ticket, st, err := m.BeginDelegatedRead(ctx, c, resourceID)
	if err != nil {
		return err
	}
	if err := read(ctx, st); err != nil {
		if ferr := m.FailDelegatedRead(ctx, ticket, err); ferr != nil {
			return ferr
		}
		return err
	}
	return m.CompleteDelegatedRead(ctx, ticket)
}

func runDelegatedWrite(m *Module, ctx context.Context, c DelegatedCaller, w DelegatedWrite, do func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) error) error {
	ticket, st, actor, err := m.BeginDelegatedWrite(ctx, c, w)
	if err != nil {
		return err
	}
	if err := do(ctx, st, actor); err != nil {
		return err
	}
	return m.CompleteDelegatedWrite(ctx, ticket)
}
