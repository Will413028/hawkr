package identity

import (
	"context"
	"strconv"
	"uuid"

	"connectrpc.com/connect"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/identity/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/redact"
)

const maxBatchReferences = 100

func parseIDs(path string, raw []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, len(raw))
	for i, s := range raw {
		id, err := rpc.ParseID(path, s)
		if err != nil {
			return nil, err
		}
		out[i] = id
	}
	return out, nil
}

func parseEntityIDs[I any, P ids.Pointer[I]](path string, raw []string) ([]I, error) {
	out := make([]I, len(raw))
	for i, s := range raw {
		id, err := rpc.ParseEntityID[I, P](path, s)
		if err != nil {
			return nil, err
		}
		out[i] = id
	}
	return out, nil
}

func (h *Admin) BatchGetAdmins(ctx context.Context, req *connect.Request[adminpb.BatchGetAdminsRequest]) (*connect.Response[adminpb.BatchGetAdminsResponse], error) {
	raw := req.Msg.GetIds()
	if len(raw) == 0 {
		return nil, rpc.DeveloperFieldError("ids", "ids needs at least one admin id")
	}
	if len(raw) > maxBatchReferences {
		return nil, rpc.DeveloperFieldError("ids", "ids accepts at most "+strconv.Itoa(maxBatchReferences))
	}
	ids, err := parseIDs("ids", raw)
	if err != nil {
		return nil, err
	}
	admins, err := h.m.Admins(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := &adminpb.BatchGetAdminsResponse{}
	for _, id := range ids {
		a, ok := admins[id]
		if !ok {
			continue
		}
		delete(admins, id)
		out.Admins = append(out.Admins, &adminpb.Admin{Id: a.ID.String(), Email: a.Email})
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) BatchGetAccountReferences(ctx context.Context, req *connect.Request[adminpb.BatchGetAccountReferencesRequest]) (*connect.Response[adminpb.BatchGetAccountReferencesResponse], error) {
	rawAccounts, rawBuyers := req.Msg.GetAccountIds(), req.Msg.GetBuyerIds()
	total := len(rawAccounts) + len(rawBuyers)
	if total == 0 {
		return nil, rpc.DeveloperFieldError("account_ids", "account_ids and buyer_ids need at least one id between them")
	}
	if total > maxBatchReferences {
		return nil, rpc.DeveloperFieldError("account_ids", "account_ids and buyer_ids accept at most "+strconv.Itoa(maxBatchReferences)+" ids between them")
	}
	accountIDs, err := parseEntityIDs[ids.AccountID]("account_ids", rawAccounts)
	if err != nil {
		return nil, err
	}
	buyerIDs, err := parseEntityIDs[ids.BuyerID]("buyer_ids", rawBuyers)
	if err != nil {
		return nil, err
	}
	refs, err := h.buyers.References(ctx, accountIDs, buyerIDs)
	if err != nil {
		return nil, err
	}
	byAccount := make(map[ids.AccountID]buyer.Reference, len(refs))
	byBuyer := make(map[ids.BuyerID]ids.AccountID, len(refs))
	for _, r := range refs {
		byAccount[r.AccountID], byBuyer[r.BuyerID] = r, r.AccountID
	}
	order := accountIDs
	for _, id := range buyerIDs {
		if accountID, ok := byBuyer[id]; ok {
			order = append(order, accountID)
		}
	}
	if len(order) == 0 {
		return connect.NewResponse(&adminpb.BatchGetAccountReferencesResponse{}), nil
	}
	accounts, err := h.m.Accounts(ctx, order)
	if err != nil {
		return nil, err
	}
	found := make(map[ids.AccountID]identity.Account, len(accounts))
	for _, a := range accounts {
		found[a.ID] = a
	}
	out := &adminpb.BatchGetAccountReferencesResponse{}
	for _, id := range order {
		a, ok := found[id]
		if !ok {
			continue
		}
		delete(found, id)
		out.References = append(out.References, accountReference(a, byAccount[id]))
	}
	return connect.NewResponse(out), nil
}

func accountReference(a identity.Account, b buyer.Reference) *adminpb.AccountReference {
	out := &adminpb.AccountReference{AccountId: a.ID.String(), Deleted: a.Deleted}
	if !b.BuyerID.IsZero() {
		out.BuyerId = b.BuyerID.String()
	}
	if !a.Deleted {
		out.DisplayName, out.MaskedEmail = b.DisplayName, redact.Email(a.Email)
	}
	return out
}
