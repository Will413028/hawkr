package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/session"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func errSessionInvalid(ctx context.Context) error { return session.Invalid(ctx) }

func (m *Service) Authenticate(ctx context.Context, token string) (model.Authenticated, error) {
	if token == "" {
		return model.Authenticated{}, errSessionInvalid(ctx)
	}
	if a := m.d.Admin; a != nil {
		if iss := unverifiedIssuer(token); iss != "" && a.Issuer() == iss {
			identity, err := a.Verify(ctx, token)
			if err != nil {
				if errors.Is(err, model.ErrInvalidToken) {
					return model.Authenticated{}, apperr.WithCause(errSessionInvalid(ctx), err)
				}
				return model.Authenticated{}, fmt.Errorf("identity：驗證後台 token：%w", err)
			}
			return m.authenticateAdmin(ctx, identity)
		}
	}
	return m.d.Sessions.Resolve(ctx, token)
}

func unverifiedIssuer(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var c struct {
		Issuer string `json:"iss"`
	}
	if json.Unmarshal(payload, &c) != nil {
		return ""
	}
	return c.Issuer
}

func (m *Service) authenticateAdmin(ctx context.Context, a model.AdminIdentity) (model.Authenticated, error) {
	row, err := m.q(ctx).ResolveAdmin(ctx, a.Subject)
	switch {
	case err == nil:
		return adminAuthenticated(row.ID, row.Roles), nil
	case !errors.Is(err, pgx.ErrNoRows):
		return model.Authenticated{}, fmt.Errorf("identity：讀取管理員：%w", err)
	}
	id, err := m.q(ctx).InsertAdmin(ctx, store.InsertAdminParams{
		ID: ids.New[ids.AdminID](m.d.NewID), AccessSubject: a.Subject, Email: a.Email, Now: m.d.Now(),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		if row, err = m.q(ctx).ResolveAdmin(ctx, a.Subject); err != nil {
			return model.Authenticated{}, fmt.Errorf("identity：讀取剛建立的管理員：%w", err)
		}
		return adminAuthenticated(row.ID, row.Roles), nil
	}
	if err != nil {
		return model.Authenticated{}, fmt.Errorf("identity：建立管理員：%w", err)
	}
	m.d.Logger.InfoContext(ctx, "identity.admin_created", "admin_id", id)
	return adminAuthenticated(id, nil), nil
}

func adminAuthenticated(id ids.AdminID, roles []string) model.Authenticated {
	adminRoles := make([]adminperm.Role, len(roles))
	for i, r := range roles {
		adminRoles[i] = adminperm.Role(r)
	}
	return model.Authenticated{Principal: model.Principal{Kind: model.PrincipalAdmin, AdminID: id, AdminRoles: adminRoles}}
}

type Deps struct {
	DB       *db.DB
	Sessions *session.Service
	Admin    model.AdminVerifier
	Now      func() time.Time
	NewID    func() uuid.UUID
	Logger   *slog.Logger
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (m *Service) q(ctx context.Context) *store.Queries { return store.New(m.d.DB.Conn(ctx)) }
