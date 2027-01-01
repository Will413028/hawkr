package session

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const maxReturnPath = 2048

func errFlowInvalid(ctx context.Context) error {
	return apperr.ForUser(apperr.KindUnauthenticated, text.IdentityLoginFlowExpired(uitext.LocaleFrom(ctx)))
}

func ValidReturnPath(p string) bool {
	if p == "" || len(p) > maxReturnPath || p[0] != '/' {
		return false
	}
	if len(p) > 1 && (p[1] == '/' || p[1] == '\\') {
		return false
	}
	return !strings.ContainsFunc(p, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

func (s *Service) BeginLoginFlow(ctx context.Context, in model.LoginFlowInput) (model.LoginFlowStart, error) {
	if !in.Provider.Valid() {
		return model.LoginFlowStart{}, apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("unsupported sign-in provider %q", in.Provider)).On("Provider")
	}
	if !ValidReturnPath(in.ReturnPath) {
		return model.LoginFlowStart{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "return path must be a relative path on this site").On("ReturnPath")
	}
	var secrets [4]string
	for i := range secrets {
		v, err := newSecret()
		if err != nil {
			return model.LoginFlowStart{}, err
		}
		secrets[i] = v
	}
	start := model.LoginFlowStart{State: secrets[0], Nonce: secrets[1], CodeVerifier: secrets[2], Binding: secrets[3]}
	now := s.d.Now()
	q := s.q(ctx)
	if _, err := q.DeleteExpiredLoginFlows(ctx, now); err != nil {
		return model.LoginFlowStart{}, fmt.Errorf("identity：清除逾時的登入流程：%w", err)
	}
	if err := q.InsertLoginFlow(ctx, store.InsertLoginFlowParams{
		StateHash: Hash(start.State), Provider: string(in.Provider), CodeVerifier: start.CodeVerifier, Nonce: start.Nonce,
		ReturnPath: in.ReturnPath, BindingHash: Hash(start.Binding), LinkAccountID: in.LinkAccountID,
		Now: now, ExpiresAt: now.Add(FlowTTL),
	}); err != nil {
		return model.LoginFlowStart{}, fmt.Errorf("identity：寫入登入流程：%w", err)
	}
	return start, nil
}

func (s *Service) ConsumeLoginFlow(ctx context.Context, state, binding string, want model.Provider) (model.LoginFlow, error) {
	if len(state) != tokenLen {
		return model.LoginFlow{}, errFlowInvalid(ctx)
	}
	row, err := s.q(ctx).ConsumeLoginFlow(ctx, Hash(state))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.LoginFlow{}, errFlowInvalid(ctx)
	}
	if err != nil {
		return model.LoginFlow{}, fmt.Errorf("identity：取出登入流程：%w", err)
	}
	now := s.d.Now()
	switch {
	case !now.Before(row.ExpiresAt):
		s.d.Logger.InfoContext(ctx, "identity.login_flow_expired")
	case model.Provider(row.Provider) != want:
		s.d.Logger.InfoContext(ctx, "identity.login_flow_provider_mismatch", "want", want)
	case subtle.ConstantTimeCompare(Hash(binding), row.BindingHash) != 1:
		s.d.Logger.InfoContext(ctx, "identity.login_flow_cookie_mismatch")
	default:
		return model.LoginFlow{
			Provider: model.Provider(row.Provider), CodeVerifier: row.CodeVerifier, Nonce: row.Nonce,
			ReturnPath: row.ReturnPath, LinkAccountID: row.LinkAccountID,
		}, nil
	}
	return model.LoginFlow{}, errFlowInvalid(ctx)
}

func (s *Service) IssueAppNonce(ctx context.Context) (string, time.Time, error) {
	nonce, err := newSecret()
	if err != nil {
		return "", time.Time{}, err
	}
	now := s.d.Now()
	q := s.q(ctx)
	if _, err := q.DeleteExpiredAppLoginNonces(ctx, now); err != nil {
		return "", time.Time{}, fmt.Errorf("identity：清除逾時的 nonce：%w", err)
	}
	expires := now.Add(AppNonceTTL)
	if err := q.InsertAppLoginNonce(ctx, store.InsertAppLoginNonceParams{NonceHash: Hash(nonce), Now: now, ExpiresAt: expires}); err != nil {
		return "", time.Time{}, fmt.Errorf("identity：寫入 nonce：%w", err)
	}
	return nonce, expires, nil
}

func (s *Service) ConsumeAppNonce(ctx context.Context, nonce string) error {
	if len(nonce) != tokenLen {
		return errFlowInvalid(ctx)
	}
	expires, err := s.q(ctx).ConsumeAppLoginNonce(ctx, Hash(nonce))
	if errors.Is(err, pgx.ErrNoRows) {
		return errFlowInvalid(ctx)
	}
	if err != nil {
		return fmt.Errorf("identity：取出 nonce：%w", err)
	}
	if !s.d.Now().Before(expires) {
		return errFlowInvalid(ctx)
	}
	return nil
}
