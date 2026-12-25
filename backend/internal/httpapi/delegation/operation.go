package delegation

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/protobuf/proto"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
)

func ParseRequestID(requestID string) (uuid.UUID, error) {
	id, err := rpc.ParseRequestID(requestID)
	if err != nil || id == nil {
		return uuid.UUID{}, rpc.DeveloperFieldError("request_id", "request_id is required and must be a UUIDv4")
	}
	return *id, nil
}

type ReadRunner interface {
	BeginDelegatedRead(ctx context.Context, c moddelegation.DelegatedCaller, resourceID string) (moddelegation.DelegatedReadTicket, seller.Store, error)
	CompleteDelegatedRead(ctx context.Context, t moddelegation.DelegatedReadTicket) error
	FailDelegatedRead(ctx context.Context, t moddelegation.DelegatedReadTicket, cause error) error
}

type Runner interface {
	ReadRunner
	CheckDelegated(ctx context.Context, c moddelegation.DelegatedCaller) error
	BeginDelegatedWrite(ctx context.Context, c moddelegation.DelegatedCaller, w moddelegation.DelegatedWrite) (moddelegation.DelegatedWriteTicket, seller.Store, *delegatedactor.Actor, error)
	CompleteDelegatedWrite(ctx context.Context, t moddelegation.DelegatedWriteTicket) error
	FailDelegatedWrite(ctx context.Context, t moddelegation.DelegatedWriteTicket, cause error) error
	RecordDelegatedFailure(ctx context.Context, c moddelegation.DelegatedCaller, w moddelegation.DelegatedWrite, cause error)
	RecordDelegatedReplay(ctx context.Context, c moddelegation.DelegatedCaller, w moddelegation.DelegatedWrite) error
}

func Read(ctx context.Context, runner ReadRunner, c moddelegation.DelegatedCaller, resourceID string, read func(ctx context.Context, st seller.Store) error) error {
	ticket, st, err := runner.BeginDelegatedRead(ctx, c, resourceID)
	if err != nil {
		return err
	}
	if err := read(ctx, st); err != nil {
		if ferr := runner.FailDelegatedRead(ctx, ticket, err); ferr != nil {
			return errors.Join(err, ferr)
		}
		return err
	}
	return runner.CompleteDelegatedRead(ctx, ticket)
}

type Write[Resp proto.Message] struct {
	Procedure string
	Request   proto.Message
	Audit     moddelegation.DelegatedWrite
	New       func() Resp
}

func IdempotentWrite[Resp proto.Message](ctx context.Context, runner Runner, idem rpc.IdempotencyStore, log *slog.Logger, c moddelegation.DelegatedCaller, w Write[Resp],
	do func(ctx context.Context, st seller.Store, actor *delegatedactor.Actor) (Resp, error)) (Resp, error) {
	var zero Resp
	hash, err := rpc.RequestHash(w.Request)
	if err != nil {
		return zero, err
	}
	if err := runner.CheckDelegated(ctx, c); err != nil {
		runner.RecordDelegatedFailure(ctx, c, w.Audit, err)
		return zero, err
	}
	key := idempotency.Key{StoreID: c.Session.Target.StoreID, Method: w.Procedure, RequestID: w.Audit.RequestID}
	var begun *moddelegation.DelegatedWriteTicket
	write := func(ctx context.Context) (Resp, error) {
		ticket, st, actor, err := runner.BeginDelegatedWrite(ctx, c, w.Audit)
		if err != nil {
			return zero, err
		}
		begun = &ticket
		resp, err := do(ctx, st, actor)
		if err != nil {
			return zero, err
		}
		return resp, runner.CompleteDelegatedWrite(ctx, ticket)
	}
	out, info, err := rpc.Idempotent(ctx, idem, key, hash, w.New, func(ctx context.Context) (Resp, error) {
		resp, err := write(ctx)
		if _, denied := moddelegation.DelegationDenialOf(err); denied {
			return zero, rpc.NotKept(err)
		}
		if err != nil {
			return zero, err
		}
		return resp, nil
	})
	switch {
	case info.Replayed:
		if rerr := runner.RecordDelegatedReplay(ctx, c, w.Audit); rerr != nil {
			log.ErrorContext(ctx, "httpapi/delegation：重送的代行請求沒有寫進稽核", "procedure", w.Procedure, "err", rerr)
		}
	case err != nil && begun != nil:
		if ferr := runner.FailDelegatedWrite(ctx, *begun, err); ferr != nil {
			log.ErrorContext(ctx, "httpapi/delegation：失敗的代行寫入沒有寫進稽核", "procedure", w.Procedure, "err", ferr)
		}
	case err != nil:
		runner.RecordDelegatedFailure(ctx, c, w.Audit, err)
	}
	return out, err
}
