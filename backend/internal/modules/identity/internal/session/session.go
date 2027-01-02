package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	WebIdle = 7 * 24 * time.Hour
	AppIdle = 14 * 24 * time.Hour

	Absolute = 90 * 24 * time.Hour

	ReauthWindow = 15 * time.Minute

	RenewEvery = 24 * time.Hour

	FlowTTL     = 10 * time.Minute
	AppNonceTTL = 5 * time.Minute

	tokenBytes = 32
	tokenLen   = 43
)

func Invalid(ctx context.Context) error {
	return apperr.ForUser(apperr.KindUnauthenticated, text.IdentitySessionExpired(uitext.LocaleFrom(ctx)))
}

func Idle(c model.ClientKind) time.Duration {
	if c == model.ClientApp {
		return AppIdle
	}
	return WebIdle
}

type Deps struct {
	DB     *db.DB
	Now    func() time.Time
	Logger *slog.Logger
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func newSecret() (string, error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("identity：產生隨機值：%w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func Hash(secret string) []byte {
	h := sha256.Sum256([]byte(secret))
	return h[:]
}

type Issued struct {
	Token             string
	ID                uuid.UUID
	AbsoluteExpiresAt time.Time
}

func (s *Service) Create(ctx context.Context, accountID ids.AccountID, client model.ClientKind) (Issued, error) {
	if !client.Valid() {
		return Issued{}, fmt.Errorf("identity：未知的 client 種類 %q", client)
	}
	token, err := newSecret()
	if err != nil {
		return Issued{}, err
	}
	now := s.d.Now()
	q := s.q(ctx)
	if _, err := q.DeleteExpiredSessionsOfAccount(ctx, store.DeleteExpiredSessionsOfAccountParams{
		AccountID: accountID, Now: now, WebIdleBefore: now.Add(-WebIdle), AppIdleBefore: now.Add(-AppIdle),
	}); err != nil {
		return Issued{}, fmt.Errorf("identity：清除逾時的 session：%w", err)
	}
	absolute := now.Add(Absolute)
	id, err := q.InsertSession(ctx, store.InsertSessionParams{
		TokenHash: Hash(token), AccountID: accountID, Client: string(client), Now: now, AbsoluteExpiresAt: absolute,
	})
	if err != nil {
		return Issued{}, fmt.Errorf("identity：建立 session：%w", err)
	}
	return Issued{Token: token, ID: id, AbsoluteExpiresAt: absolute}, nil
}

func Expired(client model.ClientKind, lastUsedAt, absoluteExpiresAt, now time.Time) bool {
	return !now.Before(absoluteExpiresAt) || !now.Before(lastUsedAt.Add(Idle(client)))
}

func (s *Service) Resolve(ctx context.Context, token string) (model.Authenticated, error) {
	if len(token) != tokenLen {
		return model.Authenticated{}, Invalid(ctx)
	}
	q := s.q(ctx)
	hash := Hash(token)
	now := s.d.Now()
	row, err := q.ResolveSession(ctx, store.ResolveSessionParams{TokenHash: hash, Now: now})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Authenticated{}, Invalid(ctx)
	}
	if err != nil {
		return model.Authenticated{}, fmt.Errorf("identity：讀取 session：%w", err)
	}
	if row.DeletedAt != nil || Expired(model.ClientKind(row.Client), row.LastUsedAt, row.AbsoluteExpiresAt, now) {
		if _, err := q.DeleteSessionByTokenHash(ctx, hash); err != nil {
			s.d.Logger.WarnContext(ctx, "identity.expired_session_delete_failed", "error", err)
		}
		return model.Authenticated{}, Invalid(ctx)
	}
	if !now.Before(row.LastUsedAt.Add(RenewEvery)) {
		if _, err := q.RenewSession(ctx, store.RenewSessionParams{ID: row.ID, Now: now, RenewBefore: now.Add(-RenewEvery)}); err != nil {
			return model.Authenticated{}, fmt.Errorf("identity：session 續期：%w", err)
		}
	}
	roles := make([]model.Role, len(row.Roles))
	for i, r := range row.Roles {
		roles[i] = model.Role(r)
	}
	return model.Authenticated{
		Principal:   model.Principal{Kind: model.PrincipalAccount, AccountID: row.AccountID, Roles: roles},
		SuspendedAt: row.SuspendedAt,
		Session:     &model.SessionRef{ID: row.ID, Client: model.ClientKind(row.Client)},
	}, nil
}

func (s *Service) SignOut(ctx context.Context, token string) error {
	if len(token) != tokenLen {
		return nil
	}
	if _, err := s.q(ctx).DeleteSessionByTokenHash(ctx, Hash(token)); err != nil {
		return fmt.Errorf("identity：登出：%w", err)
	}
	return nil
}

func (s *Service) List(ctx context.Context, accountID ids.AccountID) ([]model.SessionInfo, error) {
	rows, err := s.q(ctx).ListSessionsOfAccount(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("identity：列出 session：%w", err)
	}
	out := make([]model.SessionInfo, len(rows))
	for i, r := range rows {
		out[i] = model.SessionInfo{
			ID: r.ID, AccountID: r.AccountID, Client: model.ClientKind(r.Client), CreatedAt: r.CreatedAt,
			LastUsedAt: r.LastUsedAt, AbsoluteExpiresAt: r.AbsoluteExpiresAt, AuthTime: r.AuthTime,
		}
	}
	return out, nil
}

func (s *Service) Revoke(ctx context.Context, accountID ids.AccountID, id uuid.UUID) error {
	n, err := s.q(ctx).DeleteSessionOfAccount(ctx, store.DeleteSessionOfAccountParams{ID: id, AccountID: accountID})
	if err != nil {
		return fmt.Errorf("identity：終止 session：%w", err)
	}
	if n == 0 {
		return apperr.ForUser(apperr.KindNotFound, text.IdentitySignedInDeviceNotFound(uitext.LocaleFrom(ctx)))
	}
	return nil
}

func (Issued) LogValue() slog.Value { return slog.StringValue("***") }
