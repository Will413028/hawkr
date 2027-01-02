package identity

import (
	"context"
	"fmt"
	"strings"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/identity/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/identity/v1/identityv1connect"
	moderationpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/identity/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
	"github.com/Will413028/hawkr/backend/internal/platform/redact"
	"github.com/Will413028/hawkr/backend/internal/platform/reveal"
)

type AdminAccounts interface {
	Admin(ctx context.Context, adminID uuid.UUID) (identity.Admin, error)
	ListAccounts(ctx context.Context, in identity.ListAccountsInput) (identity.AccountPage, error)
	ListAdmins(ctx context.Context, in identity.ListAdminsInput) (identity.AdminPage, error)
	Account(ctx context.Context, id ids.AccountID) (identity.Account, error)
	Accounts(ctx context.Context, ids []ids.AccountID) ([]identity.Account, error)
	Admins(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]identity.Admin, error)
	AdminRevealEmail(ctx context.Context, actor adminaudit.Actor, accountID ids.AccountID, grounds reveal.ContactGrounds) (string, error)
}

type AccountBuyers interface {
	CurrentBuyerIDsByAccounts(ctx context.Context, accountIDs []ids.AccountID) (map[ids.AccountID]ids.BuyerID, error)
	AccountIDByBuyerID(ctx context.Context, buyerID ids.BuyerID) (ids.AccountID, error)
	AccountRestricted(ctx context.Context, accountID ids.AccountID) (bool, error)
	References(ctx context.Context, accountIDs []ids.AccountID, buyerIDs []ids.BuyerID) ([]buyer.Reference, error)
}

type BuyerMeasureKinds interface {
	CreatableBuyerMeasureKinds(context.Context, ids.BuyerID) ([]moderation.MeasureKind, error)
}

type Admin struct {
	m        AdminAccounts
	d        *delegation.Module
	deletion *offboarding.Module
	buyers   AccountBuyers
	measures BuyerMeasureKinds
}

var _ identityv1connect.IdentityAdminServiceHandler = (*Admin)(nil)

func NewAdmin(m AdminAccounts, d *delegation.Module, deletion *offboarding.Module, buyers AccountBuyers, measures BuyerMeasureKinds) *Admin {
	return &Admin{m: m, d: d, deletion: deletion, buyers: buyers, measures: measures}
}

func (h *Admin) GetSession(ctx context.Context, _ *connect.Request[adminpb.GetSessionRequest]) (*connect.Response[adminpb.GetSessionResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	a, err := h.m.Admin(ctx, adminID)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(adminSession(a)), nil
}

func adminSession(a identity.Admin) *adminpb.GetSessionResponse {
	return &adminpb.GetSessionResponse{
		Admin:                  &adminpb.Admin{Id: a.ID.String(), Email: a.Email},
		AvailableCurrencyCodes: money.Codes(),
	}
}

func (h *Admin) ListAdmins(ctx context.Context, req *connect.Request[adminpb.ListAdminsRequest]) (*connect.Response[adminpb.ListAdminsResponse], error) {
	scope := rpc.FilterScope(identityv1connect.IdentityAdminServiceListAdminsProcedure)
	key, err := rpc.DecodePageToken(scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	var after *identity.AdminCursor
	if key != nil {
		after, err = decodeAdminCursor(key)
		if err != nil {
			return nil, err
		}
	}
	page, err := h.m.ListAdmins(ctx, identity.ListAdminsInput{After: after, Size: req.Msg.GetPageSize()})
	if err != nil {
		return nil, err
	}
	var next []byte
	if page.Next != nil {
		next = encodeAdminCursor(page.Next)
	}
	out := &adminpb.ListAdminsResponse{
		Admins:        make([]*adminpb.Admin, len(page.Admins)),
		NextPageToken: rpc.EncodePageToken(scope, next),
	}
	for i, a := range page.Admins {
		out.Admins[i] = &adminpb.Admin{Id: a.ID.String(), Email: a.Email}
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) ListAccounts(ctx context.Context, req *connect.Request[adminpb.ListAccountsRequest]) (*connect.Response[adminpb.ListAccountsResponse], error) {
	role := rpc.EnumFromProto[identity.Role](req.Msg.GetRole())
	if role != "" && role != identity.RoleSeller {
		return nil, rpc.DeveloperError(connect.CodeInvalidArgument, fmt.Sprintf("role %s is not a known role", req.Msg.GetRole()))
	}
	f := identity.AccountFilter{Role: role, Query: req.Msg.GetQuery(), Email: req.Msg.GetEmail()}
	buyerFilter := req.Msg.GetBuyerId()
	if buyerFilter != "" && strings.TrimSpace(f.Email) != "" {
		return nil, rpc.DeveloperFieldError("buyer_id", "buyer_id cannot be combined with email")
	}
	scope := rpc.FilterScope(identityv1connect.IdentityAdminServiceListAccountsProcedure, string(f.Role), f.Query, f.Email, buyerFilter)
	key, err := rpc.DecodePageToken(scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	var after *identity.AccountCursor
	if key != nil {
		if after, err = decodeAccountCursor(key); err != nil {
			return nil, err
		}
	}
	if buyerFilter != "" {
		buyerID, err := rpc.ParseEntityID[ids.BuyerID]("buyer_id", buyerFilter)
		if err != nil {
			return nil, err
		}
		f.Owner, err = h.buyers.AccountIDByBuyerID(ctx, buyerID)
		if apperr.KindOf(err) == apperr.KindNotFound {
			return connect.NewResponse(&adminpb.ListAccountsResponse{}), nil
		}
		if err != nil {
			return nil, err
		}
	}
	page, err := h.m.ListAccounts(ctx, identity.ListAccountsInput{Filter: f, After: after, Size: req.Msg.GetPageSize()})
	if err != nil {
		return nil, err
	}
	out := &adminpb.ListAccountsResponse{
		NextPageToken: rpc.EncodePageToken(scope, encodeAccountCursor(page.Next)),
		TotalSize:     int32(min(page.Total, int64(^uint32(0)>>1))), //nolint:gosec // count is nonnegative and capped at MaxInt32
	}
	if out.Accounts, _, err = h.accountPBs(ctx, page.Accounts); err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) accountPBs(ctx context.Context, accounts []identity.Account) ([]*adminpb.Account, map[ids.AccountID]ids.BuyerID, error) {
	ids := make([]ids.AccountID, len(accounts))
	for i, a := range accounts {
		ids[i] = a.ID
	}
	buyerIDs, err := h.buyers.CurrentBuyerIDsByAccounts(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	out := make([]*adminpb.Account, len(accounts))
	for i, a := range accounts {
		out[i] = AccountPB(a)
		if buyerID, ok := buyerIDs[a.ID]; ok {
			out[i].BuyerId = buyerID.String()
		}
	}
	return out, buyerIDs, nil
}

func AccountPB(a identity.Account) *adminpb.Account {
	roles := make([]pb.Role, len(a.Roles))
	for j, r := range a.Roles {
		roles[j] = rpc.EnumToProto[pb.Role](r)
	}
	return &adminpb.Account{
		Id: a.ID.String(), Email: redact.Email(a.Email), Roles: roles, Suspended: a.Suspended,
		CreateTime: timestamppb.New(a.CreatedAt),
	}
}

func (h *Admin) GetAccount(ctx context.Context, req *connect.Request[adminpb.GetAccountRequest]) (*connect.Response[adminpb.GetAccountResponse], error) {
	id, err := rpc.ParseEntityID[ids.AccountID]("account_id", req.Msg.GetAccountId())
	if err != nil {
		return nil, err
	}
	a, err := h.m.Account(ctx, id)
	if err != nil {
		return nil, err
	}
	if a.Deleted {
		return nil, apperr.ForUser(apperr.KindNotFound, text.IdentityAccountNotFound(text.IdentityAccountNotFoundArgs{Id: id.String()}))
	}
	accounts, buyerIDs, err := h.accountPBs(ctx, []identity.Account{a})
	if err != nil {
		return nil, err
	}
	out := &adminpb.GetAccountResponse{Account: accounts[0]}
	if out.BuyerRestricted, err = h.buyers.AccountRestricted(ctx, id); err != nil {
		return nil, err
	}
	buyerID, ok := buyerIDs[id]
	if !ok {
		return connect.NewResponse(out), nil
	}
	kinds, err := h.measures.CreatableBuyerMeasureKinds(ctx, buyerID)
	if err != nil {
		return nil, err
	}
	for _, k := range kinds {
		out.CreatableMeasureKinds = append(out.CreatableMeasureKinds, rpc.EnumToProto[moderationpb.MeasureKind](k))
	}
	return connect.NewResponse(out), nil
}

var revealEmailPaths = rpc.FieldPaths{"reason": "reason", "case_reference": "case_reference"}

func (h *Admin) RevealAccountEmail(ctx context.Context, req *connect.Request[adminpb.RevealAccountEmailRequest]) (*connect.Response[adminpb.RevealAccountEmailResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	accountID, err := rpc.ParseEntityID[ids.AccountID]("account_id", req.Msg.GetAccountId())
	if err != nil {
		return nil, err
	}
	grounds := reveal.ContactGrounds{
		Reason:        rpc.EnumFromProto[reveal.ContactReason](req.Msg.GetReason()),
		CaseReference: req.Msg.GetCaseReference(),
	}
	email, err := h.m.AdminRevealEmail(ctx, adminaudit.Actor{AdminID: adminID, Action: req.Spec().Procedure}, accountID, grounds)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, revealEmailPaths)
	}
	return connect.NewResponse(&adminpb.RevealAccountEmailResponse{Email: email}), nil
}

var deleteAccountPaths = rpc.FieldPaths{"Reason": "reason", "AccountID": "account_id"}

func (h *Admin) DeleteAccount(ctx context.Context, req *connect.Request[adminpb.DeleteAccountRequest]) (*connect.Response[adminpb.DeleteAccountResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	accountID, err := rpc.ParseEntityID[ids.AccountID]("account_id", req.Msg.GetAccountId())
	if err != nil {
		return nil, err
	}
	state, err := h.deletion.Request(ctx, offboarding.RequestInput{
		AccountID: accountID, Requester: offboarding.Admin, OperatorAdminID: &adminID, Reason: req.Msg.GetReason(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, deleteAccountPaths)
	}
	result := pb.DeleteAccountResponse_DELETION_STATE_DELETED
	if state == offboarding.PendingOrders {
		result = pb.DeleteAccountResponse_DELETION_STATE_PENDING_ORDERS
	}
	return connect.NewResponse(&adminpb.DeleteAccountResponse{State: result}), nil
}

func (h *Admin) SignOut(ctx context.Context, _ *connect.Request[adminpb.SignOutRequest]) (*connect.Response[adminpb.SignOutResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.d.EndDelegationsOfAdmin(ctx, adminID); err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.SignOutResponse{}), nil
}

func encodeAdminCursor(c *identity.AdminCursor) []byte {
	return rpc.EncodeTimeIDKey(c.CreatedAt, c.ID)
}

func decodeAdminCursor(b []byte) (*identity.AdminCursor, error) {
	at, id, err := rpc.DecodeTimeIDKey[ids.AdminID](b)
	if err != nil {
		return nil, err
	}
	return &identity.AdminCursor{CreatedAt: at, ID: id.UUID()}, nil
}

func encodeAccountCursor(c *identity.AccountCursor) []byte {
	if c == nil {
		return nil
	}
	return rpc.EncodeTimeIDKey(c.CreatedAt, c.ID.UUID())
}

func decodeAccountCursor(b []byte) (*identity.AccountCursor, error) {
	at, id, err := rpc.DecodeTimeIDKey[ids.AccountID](b)
	if err != nil {
		return nil, err
	}
	return &identity.AccountCursor{CreatedAt: at, ID: id}, nil
}
