package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/identity/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/identity/v1/identityv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type AppVerifier interface {
	Provider() identity.Provider

	Verify(ctx context.Context, idToken, wantNonce string) (identity.ProviderIdentity, error)
}

type appLoginModule interface {
	IssueAppNonce(ctx context.Context) (string, time.Time, error)
	ConsumeAppNonce(ctx context.Context, nonce string) error
	Login(ctx context.Context, in identity.LoginInput) (identity.LoginResult, error)
	LinkIdentity(ctx context.Context, accountID ids.AccountID, id identity.ProviderIdentity) error
}

type AppLogin struct {
	m         appLoginModule
	verifiers map[identity.Provider]AppVerifier
}

func NewAppLogin(m appLoginModule, verifiers ...AppVerifier) (*AppLogin, error) {
	if m == nil {
		return nil, errors.New("httpapi：App 登入需要 identity 模組")
	}
	a := &AppLogin{m: m, verifiers: map[identity.Provider]AppVerifier{}}
	for _, v := range verifiers {
		if !v.Provider().Valid() {
			return nil, fmt.Errorf("httpapi：App 登入的 provider %q 不是已知的值", v.Provider())
		}
		if _, dup := a.verifiers[v.Provider()]; dup {
			return nil, fmt.Errorf("httpapi：App 登入的 provider %q 設定了兩次", v.Provider())
		}
		a.verifiers[v.Provider()] = v
	}
	return a, nil
}

func (a *AppLogin) identityOf(ctx context.Context, provider pb.LoginProvider, idToken, nonce string) (identity.ProviderIdentity, error) {
	if provider == pb.LoginProvider_LOGIN_PROVIDER_UNSPECIFIED {
		return identity.ProviderIdentity{}, rpc.DeveloperFieldError("provider", "provider is required")
	}
	p := rpc.EnumFromProto[identity.Provider](provider)
	if !p.Valid() {
		return identity.ProviderIdentity{}, rpc.DeveloperError(connect.CodeInvalidArgument, fmt.Sprintf("provider %s is not a known login provider", provider))
	}
	if idToken == "" {
		return identity.ProviderIdentity{}, rpc.DeveloperFieldError("id_token", "id_token is required")
	}
	if nonce == "" {
		return identity.ProviderIdentity{}, rpc.DeveloperFieldError("nonce", "nonce is required")
	}
	v, ok := a.verifiers[p]
	if !ok {
		return identity.ProviderIdentity{}, apperr.ForUser(apperr.KindUnavailable, text.IdentityProviderUnavailable(uitext.LocaleFrom(ctx)))
	}
	id, err := v.Verify(ctx, idToken, nonce)
	switch {
	case errors.Is(err, identity.ErrInvalidToken):
		return identity.ProviderIdentity{}, apperr.WithCause(apperr.ForUser(apperr.KindUnauthenticated, text.IdentityCredentialInvalid(uitext.LocaleFrom(ctx))), err)
	case err != nil:
		return identity.ProviderIdentity{}, apperr.WithCause(apperr.ForUser(apperr.KindUnavailable, text.IdentityProviderUnreachable(uitext.LocaleFrom(ctx))), err)
	}
	if err := a.m.ConsumeAppNonce(ctx, nonce); err != nil {
		return identity.ProviderIdentity{}, err
	}
	return id, nil
}

type Public struct{ login *AppLogin }

var _ identityv1connect.IdentityPublicServiceHandler = (*Public)(nil)

func NewPublic(login *AppLogin) *Public { return &Public{login: login} }

func (h *Public) IssueAppLoginNonce(ctx context.Context, _ *connect.Request[pb.IssueAppLoginNonceRequest]) (*connect.Response[pb.IssueAppLoginNonceResponse], error) {
	nonce, expires, err := h.login.m.IssueAppNonce(ctx)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.IssueAppLoginNonceResponse{Nonce: nonce, ExpireTime: timestamppb.New(expires)}), nil
}

func (h *Public) ExchangeIdToken(ctx context.Context, req *connect.Request[pb.ExchangeIdTokenRequest]) (*connect.Response[pb.ExchangeIdTokenResponse], error) {
	id, err := h.login.identityOf(ctx, req.Msg.GetProvider(), req.Msg.GetIdToken(), req.Msg.GetNonce())
	if err != nil {
		return nil, err
	}
	previous := ""
	if token, source := rpc.CredentialFromHeader(req.Header()); source == rpc.CredentialBearer {
		previous = token
	}
	locale, _ := uitext.RequestedLocale(ctx)
	res, err := h.login.m.Login(ctx, identity.LoginInput{Identity: id, Client: identity.ClientApp, PreviousToken: previous, Locale: locale})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.ExchangeIdTokenResponse{
		SessionToken:       res.Token,
		AbsoluteExpireTime: timestamppb.New(res.AbsoluteExpiresAt),
		IdleTimeout:        durationpb.New(identity.SessionIdleTimeout(identity.ClientApp)),
	}), nil
}
