package login

import (
	"context"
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
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Deps struct {
	DB       *db.DB
	Events   *events.Bus
	Sessions *session.Service
	Now      func() time.Time
	Logger   *slog.Logger
	NewID    func() uuid.UUID
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

var errRace = errors.New("identity：並發的首次登入")

const maxAttempts = 2

const gmailDomain = "gmail.com"

func normalize(id model.ProviderIdentity) (model.ProviderIdentity, error) {
	if !id.Provider.Valid() {
		return id, apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("unsupported sign-in provider %q", id.Provider)).On("Provider")
	}
	if id.Subject == "" {
		return id, apperr.DeveloperOnly(apperr.KindInvalidInput, "provider subject is required").On("Subject")
	}
	id.Email = trimtext.Trim(id.Email)
	id.HostedDomain = trimtext.Trim(id.HostedDomain)
	id.Name = trimtext.Trim(id.Name)
	if id.Email == "" {
		id.EmailVerified = false
	}
	return id, nil
}

func verifiedEmail(id model.ProviderIdentity) *string {
	if id.EmailVerified && id.Email != "" {
		return &id.Email
	}
	return nil
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func AutoLinkEligible(id model.ProviderIdentity) bool {
	if id.Provider != model.ProviderGoogle || !id.EmailVerified || id.Email == "" {
		return false
	}
	at := strings.LastIndexByte(id.Email, '@')
	if at < 0 {
		return false
	}
	domain := id.Email[at+1:]
	if id.HostedDomain != "" {
		return strings.EqualFold(domain, id.HostedDomain)
	}
	return strings.EqualFold(domain, gmailDomain)
}

func (s *Service) Login(ctx context.Context, in model.LoginInput) (model.LoginResult, error) {
	id, err := normalize(in.Identity)
	if err != nil {
		return model.LoginResult{}, err
	}
	if !in.Client.Valid() {
		return model.LoginResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("unsupported client kind %q", in.Client)).On("Client")
	}
	in.Identity = id
	if in.Locale != "" && !model.ValidLocale(in.Locale) {
		return model.LoginResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("unsupported locale %q", in.Locale)).On("Locale")
	}
	for range maxAttempts {
		var res model.LoginResult
		err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
			var txErr error
			res, txErr = s.login(ctx, in)
			return txErr
		})
		if !errors.Is(err, errRace) {
			return res, err
		}
	}
	return model.LoginResult{}, fmt.Errorf("identity：登入連續撞到並發的首次登入：%w", err)
}

func (s *Service) login(ctx context.Context, in model.LoginInput) (model.LoginResult, error) {
	q := s.q(ctx)
	id := in.Identity
	now := s.d.Now()
	var res model.LoginResult

	existing, err := q.GetIdentity(ctx, store.GetIdentityParams{Provider: string(id.Provider), Subject: id.Subject})
	switch {
	case err == nil:
		if _, err := q.LockLiveAccount(ctx, existing.AccountID); errors.Is(err, pgx.ErrNoRows) {
			return res, apperr.ForUser(apperr.KindUnauthenticated, text.IdentityLoginAccountDeleted(uitext.LocaleFrom(ctx)))
		} else if err != nil {
			return res, fmt.Errorf("identity：鎖定身分的帳號：%w", err)
		}
		res.AccountID = existing.AccountID
		if err := q.UpdateIdentityClaims(ctx, store.UpdateIdentityClaimsParams{
			Provider: string(id.Provider), Subject: id.Subject, Email: nonEmpty(id.Email), EmailVerified: id.EmailVerified, AutoLinkEligible: AutoLinkEligible(id), Now: now,
		}); err != nil {
			return res, fmt.Errorf("identity：更新身分：%w", err)
		}
	case errors.Is(err, pgx.ErrNoRows):
		if res.AccountID, res.Linked, err = s.linkTarget(ctx, q, id); err != nil {
			return res, err
		}
		if !res.Linked {
			accountID, err := q.InsertFederatedAccount(ctx, store.InsertFederatedAccountParams{ID: ids.New[ids.AccountID](s.d.NewID), Email: verifiedEmail(id), Now: now})
			if err != nil {
				return res, fmt.Errorf("identity：建立帳號：%w", err)
			}
			res.AccountID, res.Created = accountID, true
		}
		if err := s.insertIdentity(ctx, q, res.AccountID, id); err != nil {
			return res, err
		}
		if res.Created {
			if err := events.Publish(ctx, s.d.Events, model.AccountCreated{AccountID: res.AccountID, Name: id.Name}); err != nil {
				return res, err
			}
		}
	default:
		return res, fmt.Errorf("identity：讀取身分：%w", err)
	}

	if email := verifiedEmail(id); email != nil && !res.Created {
		if _, err := q.UpdateAccountEmail(ctx, store.UpdateAccountEmailParams{ID: res.AccountID, Email: email, Now: now}); err != nil {
			return res, fmt.Errorf("identity：更新寄件地址：%w", err)
		}
	}
	if in.Locale != "" {
		if _, err := q.SetPreferredLocale(ctx, store.SetPreferredLocaleParams{ID: res.AccountID, Locale: string(in.Locale), Now: now}); err != nil {
			return res, fmt.Errorf("identity：更新語系：%w", err)
		}
	}
	if in.PreviousToken != "" {
		if err := s.d.Sessions.SignOut(ctx, in.PreviousToken); err != nil {
			return res, err
		}
	}
	issued, err := s.d.Sessions.Create(ctx, res.AccountID, in.Client)
	if err != nil {
		return res, err
	}
	res.Token, res.SessionID, res.AbsoluteExpiresAt = issued.Token, issued.ID, issued.AbsoluteExpiresAt
	if res.Created {
		s.d.Logger.InfoContext(ctx, "identity.account_created", "account_id", res.AccountID, "provider", id.Provider)
	}
	return res, nil
}

func (s *Service) linkTarget(ctx context.Context, q *store.Queries, id model.ProviderIdentity) (accountID ids.AccountID, linked bool, err error) {
	if !AutoLinkEligible(id) {
		return ids.AccountID{}, false, nil
	}
	matches, err := q.FindAutoLinkAccountIDsByEmail(ctx, id.Email)
	if err != nil {
		return ids.AccountID{}, false, fmt.Errorf("identity：以 email 找帳號：%w", err)
	}
	if len(matches) != 1 {
		return ids.AccountID{}, false, nil
	}
	if _, err := q.LockLiveAccount(ctx, matches[0]); errors.Is(err, pgx.ErrNoRows) {
		return ids.AccountID{}, false, nil
	} else if err != nil {
		return ids.AccountID{}, false, fmt.Errorf("identity：鎖定帳號：%w", err)
	}
	return matches[0], true, nil
}

func (s *Service) insertIdentity(ctx context.Context, q *store.Queries, accountID ids.AccountID, id model.ProviderIdentity) error {
	_, err := q.InsertIdentity(ctx, store.InsertIdentityParams{
		Provider: string(id.Provider), Subject: id.Subject, AccountID: accountID, Email: nonEmpty(id.Email),
		EmailVerified: id.EmailVerified, AutoLinkEligible: AutoLinkEligible(id), Now: s.d.Now(),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return errRace
	}
	if err != nil {
		return fmt.Errorf("identity：寫入身分：%w", err)
	}
	return nil
}

func (s *Service) Link(ctx context.Context, accountID ids.AccountID, in model.ProviderIdentity) error {
	id, err := normalize(in)
	if err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if _, err := q.LockLiveAccount(ctx, accountID); errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, text.IdentityAccountNotFound(uitext.LocaleFrom(ctx)))
		} else if err != nil {
			return fmt.Errorf("identity：鎖定帳號：%w", err)
		}
		now := s.d.Now()
		switch err := s.insertIdentity(ctx, q, accountID, id); {
		case err == nil:
		case errors.Is(err, errRace):
			existing, err := q.GetIdentity(ctx, store.GetIdentityParams{Provider: string(id.Provider), Subject: id.Subject})
			if err != nil {
				return fmt.Errorf("identity：讀取身分：%w", err)
			}
			if existing.AccountID != accountID {
				return apperr.DeveloperOnly(apperr.KindAlreadyExists, "identity is already linked to another account").WithReason(apperr.ReasonIdentityAlreadyLinked)
			}
			if err := q.UpdateIdentityClaims(ctx, store.UpdateIdentityClaimsParams{
				Provider: string(id.Provider), Subject: id.Subject, Email: nonEmpty(id.Email), EmailVerified: id.EmailVerified, AutoLinkEligible: AutoLinkEligible(id), Now: now,
			}); err != nil {
				return fmt.Errorf("identity：更新身分：%w", err)
			}
		default:
			return err
		}
		if email := verifiedEmail(id); email != nil {
			if _, err := q.UpdateAccountEmail(ctx, store.UpdateAccountEmailParams{ID: accountID, Email: email, Now: now}); err != nil {
				return fmt.Errorf("identity：更新寄件地址：%w", err)
			}
		}
		return nil
	})
}

func (s *Service) ListLinked(ctx context.Context, accountID ids.AccountID) ([]model.LinkedIdentity, error) {
	rows, err := s.q(ctx).ListIdentitiesOfAccount(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("identity：列出已連結的身分：%w", err)
	}
	out := make([]model.LinkedIdentity, len(rows))
	for i, r := range rows {
		out[i] = model.LinkedIdentity{Provider: model.Provider(r.Provider), LinkedAt: r.CreatedAt}
	}
	return out, nil
}
