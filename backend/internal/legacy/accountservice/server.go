package accountservice

import (
	"context"
	"fmt"
	"log/slog"

	"connectrpc.com/connect"

	"github.com/Will413028/hawkr/backend/internal/legacy/accounttype"
	pb "github.com/Will413028/hawkr/backend/internal/legacy/gen/account"
	"github.com/Will413028/hawkr/backend/internal/legacy/gen/account/accountconnect"
	"github.com/Will413028/hawkr/backend/internal/legacy/legacymsg"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

const (
	codeInvalidInput = 400
	codeNotFound     = 404
)

type Server struct {
	accountconnect.UnimplementedAccountServiceHandler
	m   *identity.Module
	log *slog.Logger
}

var _ accountconnect.AccountServiceHandler = (*Server)(nil)

func New(m *identity.Module, log *slog.Logger) *Server {
	return &Server{m: m, log: log}
}

func businessCode(err error) (int32, string, error) {
	switch apperr.KindOf(err) {
	case apperr.KindNotFound:
		return codeNotFound, legacymsg.Of(err), nil
	case apperr.KindInvalidInput:
		return codeInvalidInput, legacymsg.Of(err), nil
	case apperr.KindInternal, apperr.KindVersionConflict, apperr.KindAlreadyExists,
		apperr.KindFailedPrecondition, apperr.KindUnauthenticated, apperr.KindPermissionDenied,
		apperr.KindUnavailable, apperr.KindResourceExhausted:
		return 0, "", err
	default:
		return 0, "", err
	}
}

func accountInfo(a identity.Account) *pb.AccountInfo {
	status := "active"
	if a.Suspended {
		status = "suspended"
	}
	return &pb.AccountInfo{
		AccountId: a.ID, Email: a.Email, Status: status, AccountType: int32(accounttype.OfLiveAccount(a.Roles)), //nolint:gosec // role bitmask is only 1 through 3
		CreatedAt: a.CreatedAt.Unix(), UpdatedAt: a.CreatedAt.Unix(),
	}
}

func (s *Server) GetAccountInfo(ctx context.Context, req *connect.Request[pb.GetAccountInfoRequest]) (*connect.Response[pb.AccountInfoResponse], error) {
	a, err := s.m.Account(ctx, req.Msg.GetAccountId())
	if err == nil && a.Deleted {
		err = apperr.DeveloperOnly(apperr.KindNotFound, fmt.Sprintf("account %d is deleted", a.ID))
	}
	if err != nil {
		code, msg, err := businessCode(err)
		if err != nil {
			return nil, err
		}
		return connect.NewResponse(&pb.AccountInfoResponse{Code: code, Message: msg}), nil
	}
	return connect.NewResponse(&pb.AccountInfoResponse{Data: accountInfo(a)}), nil
}

func (s *Server) GetAccountInfoBatch(ctx context.Context, req *connect.Request[pb.GetAccountInfoBatchRequest]) (*connect.Response[pb.AccountInfoBatchResponse], error) {
	accounts, err := s.m.Accounts(ctx, req.Msg.GetAccountIds())
	if err != nil {
		return nil, err
	}
	out := &pb.AccountInfoBatchResponse{}
	for _, a := range accounts {
		if !a.Deleted {
			out.Data = append(out.Data, accountInfo(a))
		}
	}
	return connect.NewResponse(out), nil
}
