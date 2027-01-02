package identity

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/identity/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/identity/v1/identityv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type appIdentity interface {
	Account(ctx context.Context, id ids.AccountID) (identity.Account, error)
	LinkIdentity(ctx context.Context, accountID ids.AccountID, id identity.ProviderIdentity) error
	ListSessions(ctx context.Context, accountID ids.AccountID) ([]identity.SessionInfo, error)
	ListLinkedIdentities(ctx context.Context, accountID ids.AccountID) ([]identity.LinkedIdentity, error)
	RevokeSession(ctx context.Context, accountID ids.AccountID, sessionID identity.SessionID) error
	ContactEmail(ctx context.Context, accountID ids.AccountID) (identity.ContactEmail, bool, error)
	SetSelfEnteredEmail(ctx context.Context, accountID ids.AccountID, email string) (identity.ContactEmail, error)
	CurrentSuspension(ctx context.Context, accountID ids.AccountID) (identity.AccountSuspension, bool, error)
}

type buyerProfiles interface {
	Profile(ctx context.Context, accountID ids.AccountID) (buyer.Profile, error)
	CurrentRestriction(ctx context.Context, accountID ids.AccountID) (buyer.CurrentRestriction, bool, error)
}

type suspensionMeasures interface {
	BuyerMeasure(ctx context.Context, measureID ids.MeasureID) (moderation.BuyerMeasure, error)
}

type App struct {
	m        appIdentity
	callers  rpc.Caller
	deletion *offboarding.Module
	login    *AppLogin
	now      func() time.Time
	profiles buyerProfiles
	measures suspensionMeasures
	images   rpc.Images
	log      *slog.Logger
}

var ErrProfilesRequired = errors.New("httpapi/identity：GetSession 需要買家資料來源")

var ErrMeasuresRequired = errors.New("httpapi/identity：GetSession 需要停權措施的資料來源")

var _ identityv1connect.IdentityAppServiceHandler = (*App)(nil)

func NewApp(m appIdentity, callers rpc.Caller, deletion *offboarding.Module, login *AppLogin, now func() time.Time, profiles buyerProfiles, measures suspensionMeasures, images rpc.Images, log *slog.Logger) (*App, error) {
	if profiles == nil {
		return nil, ErrProfilesRequired
	}
	if measures == nil {
		return nil, ErrMeasuresRequired
	}
	required.Deps("identity.NewApp", map[string]bool{"Logger": log == nil})
	return &App{m: m, callers: callers, deletion: deletion, login: login, now: now, profiles: profiles, measures: measures, images: images, log: log}, nil
}

const (
	defaultSessionPageSize = 20
	maxSessionPageSize     = 100
)

func (h *App) DeleteAccount(ctx context.Context, _ *connect.Request[pb.DeleteAccountRequest]) (*connect.Response[pb.DeleteAccountResponse], error) {
	p, err := h.callers.Account(ctx)
	if err != nil {
		return nil, err
	}
	state, err := h.deletion.Request(ctx, offboarding.RequestInput{AccountID: p.AccountID, Requester: offboarding.AccountOwner})
	if err != nil {
		return nil, err
	}
	result := pb.DeleteAccountResponse_DELETION_STATE_DELETED
	if state == offboarding.PendingOrders {
		result = pb.DeleteAccountResponse_DELETION_STATE_PENDING_ORDERS
	}
	return connect.NewResponse(&pb.DeleteAccountResponse{State: result}), nil
}

func (h *App) GetSession(ctx context.Context, _ *connect.Request[pb.GetSessionRequest]) (*connect.Response[pb.GetSessionResponse], error) {
	p, err := h.callers.Account(ctx)
	if err != nil {
		return nil, err
	}
	a, err := h.m.Account(ctx, p.AccountID)
	if err != nil {
		return nil, err
	}
	resp := &pb.GetSessionResponse{Account: account(a)}
	if at, suspended := rpc.SuspensionFrom(ctx); suspended {
		resp.Suspension = h.suspension(ctx, p.AccountID, at)
	}
	resp.Restriction = h.restriction(ctx, p.AccountID)
	if profile, err := h.profiles.Profile(ctx, p.AccountID); err != nil {
		if apperr.KindOf(err) != apperr.KindNotFound {
			h.log.WarnContext(ctx, "identity.session_profile_unavailable", "account_id", p.AccountID, "error", err)
		}
	} else {
		resp.DisplayName = profile.DisplayName
		if profile.Avatar != nil {
			resp.Avatar = h.images.Image(*profile.Avatar)
		}
	}
	return connect.NewResponse(resp), nil
}

func (h *App) suspension(ctx context.Context, accountID ids.AccountID, at time.Time) *pb.Suspension {
	out := &pb.Suspension{SuspendedAt: timestamppb.New(at)}
	rec, ok, err := h.m.CurrentSuspension(ctx, accountID)
	if err != nil {
		h.log.WarnContext(ctx, "identity.session_suspension_unavailable", "account_id", accountID, "error", err)
		return out
	}
	if !ok {
		return out
	}
	m, err := h.measures.BuyerMeasure(ctx, rec.MeasureID)
	if err != nil {
		h.log.WarnContext(ctx, "identity.session_suspension_measure_unavailable", "account_id", accountID, "error", err)
		return out
	}
	out.Category = rpc.EnumToProto[commonpb.PolicyCategory](m.Category)
	out.Reason = m.Statement
	return out
}

func (h *App) restriction(ctx context.Context, accountID ids.AccountID) *pb.Restriction {
	current, ok, err := h.profiles.CurrentRestriction(ctx, accountID)
	if err != nil {
		h.log.WarnContext(ctx, "identity.session_restriction_unavailable", "account_id", accountID, "error", err)
		return nil
	}
	if !ok {
		return nil
	}
	out := &pb.Restriction{RestrictedAt: timestamppb.New(current.RestrictedAt)}
	m, err := h.measures.BuyerMeasure(ctx, current.MeasureID)
	if err != nil {
		h.log.WarnContext(ctx, "identity.session_restriction_measure_unavailable", "account_id", accountID, "error", err)
		return out
	}
	out.Category = rpc.EnumToProto[commonpb.PolicyCategory](m.Category)
	out.Reason = m.Statement
	return out
}

func (h *App) signedIn(ctx context.Context) (identity.Principal, rpc.Session, error) {
	p, err := h.callers.Account(ctx)
	if err != nil {
		return identity.Principal{}, rpc.Session{}, err
	}
	s, err := h.callers.Session(ctx)
	if err != nil {
		return identity.Principal{}, rpc.Session{}, err
	}
	return p, s, nil
}

func (h *App) SignOut(ctx context.Context, _ *connect.Request[pb.SignOutRequest]) (*connect.Response[pb.SignOutResponse], error) {
	p, s, err := h.signedIn(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.m.RevokeSession(ctx, p.AccountID, s.ID); err != nil && apperr.KindOf(err) != apperr.KindNotFound {
		return nil, err
	}
	resp := connect.NewResponse(&pb.SignOutResponse{})
	if s.Source == rpc.CredentialCookie {
		resp.Header().Add("Set-Cookie", expiredCookie(rpc.SessionCookie).String())
	}
	return resp, nil
}

func (h *App) LinkIdentity(ctx context.Context, req *connect.Request[pb.LinkIdentityRequest]) (*connect.Response[pb.LinkIdentityResponse], error) {
	p, _, err := h.signedIn(ctx)
	if err != nil {
		return nil, err
	}
	id, err := h.login.identityOf(ctx, req.Msg.GetProvider(), req.Msg.GetIdToken(), req.Msg.GetNonce())
	if err != nil {
		return nil, err
	}
	if err := h.m.LinkIdentity(ctx, p.AccountID, id); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.LinkIdentityResponse{}), nil
}

type sessionCursor struct {
	Time time.Time     `json:"t"`
	ID   ids.SessionID `json:"i"`
}

func (c sessionCursor) Valid() bool { return !c.Time.IsZero() && !c.ID.IsZero() }

func (c sessionCursor) after(s identity.SessionInfo) bool {
	return s.CreatedAt.Before(c.Time) || s.CreatedAt.Equal(c.Time) && s.ID.Compare(c.ID) < 0
}

func (h *App) ListSessions(ctx context.Context, req *connect.Request[pb.ListSessionsRequest]) (*connect.Response[pb.ListSessionsResponse], error) {
	p, cur, err := h.signedIn(ctx)
	if err != nil {
		return nil, err
	}
	size, err := pagination.PageSize(req.Msg.GetPageSize(), defaultSessionPageSize, maxSessionPageSize)
	if err != nil {
		return nil, rpc.DeveloperFieldError("page_size", "page_size must not be negative")
	}
	scope := rpc.FilterScope(identityv1connect.IdentityAppServiceListSessionsProcedure, p.AccountID.String())
	after, err := rpc.ValidCursor[sessionCursor](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	all, err := h.m.ListSessions(ctx, p.AccountID)
	if err != nil {
		return nil, err
	}
	now := h.now()
	out := &pb.ListSessionsResponse{}
	var last identity.SessionInfo
	for _, s := range all {
		if identity.SessionExpired(s, now) || after != nil && !after.after(s) {
			continue
		}
		if len(out.Sessions) == int(size) {
			out.NextPageToken = rpc.TokenFor(scope, sessionCursor{Time: last.CreatedAt, ID: last.ID})
			break
		}
		out.Sessions = append(out.Sessions, &pb.LoginSession{
			Id: s.ID.String(), ClientKind: rpc.EnumToProto[pb.ClientKind](s.Client), CreateTime: timestamppb.New(s.CreatedAt),
			LastUseTime: timestamppb.New(s.LastUsedAt), Current: s.ID == cur.ID,
		})
		last = s
	}
	return connect.NewResponse(out), nil
}

func (h *App) ListLinkedIdentities(ctx context.Context, _ *connect.Request[pb.ListLinkedIdentitiesRequest]) (*connect.Response[pb.ListLinkedIdentitiesResponse], error) {
	p, _, err := h.signedIn(ctx)
	if err != nil {
		return nil, err
	}
	all, err := h.m.ListLinkedIdentities(ctx, p.AccountID)
	if err != nil {
		return nil, err
	}
	out := &pb.ListLinkedIdentitiesResponse{}
	for _, li := range all {
		provider := rpc.EnumToProto[pb.LoginProvider](li.Provider)
		if provider == pb.LoginProvider_LOGIN_PROVIDER_UNSPECIFIED {
			return nil, fmt.Errorf("httpapi/identity：帳號 %s 有不認得的登入方式 %q", p.AccountID, li.Provider)
		}
		out.Identities = append(out.Identities, &pb.LinkedIdentity{Provider: provider, LinkTime: timestamppb.New(li.LinkedAt)})
	}
	return connect.NewResponse(out), nil
}

func (h *App) RevokeSession(ctx context.Context, req *connect.Request[pb.RevokeSessionRequest]) (*connect.Response[pb.RevokeSessionResponse], error) {
	p, cur, err := h.signedIn(ctx)
	if err != nil {
		return nil, err
	}
	target, err := rpc.ParseEntityUUID[ids.SessionID]("session_id", req.Msg.GetSessionId())
	if err != nil {
		return nil, err
	}
	all, err := h.m.ListSessions(ctx, p.AccountID)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(all, func(s identity.SessionInfo) bool { return s.ID == cur.ID })
	if i < 0 {
		return nil, apperr.ForUser(apperr.KindUnauthenticated, text.IdentitySignedOut(uitext.LocaleFrom(ctx)))
	}
	if err := requireRecentAuthentication(all[i].AuthTime, h.now()); err != nil {
		return nil, err
	}
	if err := h.m.RevokeSession(ctx, p.AccountID, target); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.RevokeSessionResponse{}), nil
}

func (h *App) GetContactEmail(ctx context.Context, _ *connect.Request[pb.GetContactEmailRequest]) (*connect.Response[pb.GetContactEmailResponse], error) {
	p, _, err := h.signedIn(ctx)
	if err != nil {
		return nil, err
	}
	c, ok, err := h.m.ContactEmail(ctx, p.AccountID)
	if err != nil {
		return nil, err
	}
	resp := &pb.GetContactEmailResponse{}
	if ok {
		if resp.ContactEmail, err = contactEmail(c); err != nil {
			return nil, err
		}
	}
	return connect.NewResponse(resp), nil
}

var setContactEmailPaths = rpc.FieldPaths{"Email": "email"}

func (h *App) SetContactEmail(ctx context.Context, req *connect.Request[pb.SetContactEmailRequest]) (*connect.Response[pb.SetContactEmailResponse], error) {
	p, _, err := h.signedIn(ctx)
	if err != nil {
		return nil, err
	}
	c, err := h.m.SetSelfEnteredEmail(ctx, p.AccountID, req.Msg.GetEmail())
	if err != nil {
		return nil, rpc.WithFieldPaths(err, setContactEmailPaths)
	}
	out, err := contactEmail(c)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.SetContactEmailResponse{ContactEmail: out}), nil
}

func contactEmail(c identity.ContactEmail) (*pb.ContactEmail, error) {
	source := rpc.EnumToProto[pb.ContactEmailSource](string(c.Source))
	if source == pb.ContactEmailSource_CONTACT_EMAIL_SOURCE_UNSPECIFIED {
		return nil, fmt.Errorf("httpapi/identity：聯絡信箱有不認得的來源 %q", c.Source)
	}
	return &pb.ContactEmail{Email: c.Address, Source: source}, nil
}

func requireRecentAuthentication(authTime, now time.Time) error {
	if now.Sub(authTime) > identity.ReauthWindow {
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "recent reauthentication is required").WithReason(apperr.ReasonReauthenticationRequired)
	}
	return nil
}

func account(a identity.Account) *pb.Account {
	roles := make([]pb.Role, len(a.Roles))
	for i, r := range a.Roles {
		roles[i] = rpc.EnumToProto[pb.Role](r)
	}
	return &pb.Account{Id: a.ID.String(), Roles: roles}
}
