//go:build integration

package identity_test

import (
	"context"
	"testing"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	"github.com/Will413028/hawkr/backend/internal/httpapi/characterize"
	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/identity/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/identity/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestBatchReferencesReadLiveAndDeletedAccounts(t *testing.T) {
	t.Parallel()
	f := setup(t, options{})
	ctx := context.Background()
	account := func(user, name string) (ids.AccountID, ids.BuyerID) {
		s, err := f.app(headers("Authorization", "Bearer "+f.customerToken(t, user))).GetSession(ctx, connect.NewRequest(&pb.GetSessionRequest{}))
		if err != nil {
			t.Fatal(err)
		}
		accountID := ids.From[ids.AccountID](uuid.MustParse(s.Msg.GetAccount().GetId()))
		var buyerID ids.BuyerID
		if err := f.db.Pool().QueryRow(ctx, `UPDATE buyer.buyers SET display_name = $2 WHERE account_id = $1 RETURNING buyer_id`, accountID, name).Scan(&buyerID); err != nil {
			t.Fatal(err)
		}
		return accountID, buyerID
	}
	liveAccount, liveBuyer := account("dev_a", "Amy")
	goneAccount, goneBuyer := account("dev_b", "Bob")
	if err := f.m.DeleteAccount(ctx, goneAccount); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Pool().Exec(ctx, `UPDATE buyer.buyers SET status = 'CLOSED', deleted_at = now() WHERE buyer_id = $1 AND status <> 'CLOSED'`, goneBuyer); err != nil {
		t.Fatal(err)
	}
	characterize.GrantAdminOwner(t, f.m, f.adminToken(t, "dev_ops"))
	admin := f.admin(headers("Authorization", "Bearer "+f.adminToken(t, "dev_ops")))

	res, err := admin.BatchGetAccountReferences(ctx, connect.NewRequest(&adminpb.BatchGetAccountReferencesRequest{
		BuyerIds: []string{goneBuyer.String(), idfixture.Buyer(999).String(), liveBuyer.String()},
	}))
	if err != nil {
		t.Fatal(err)
	}
	gone := &adminpb.AccountReference{AccountId: goneAccount.String(), BuyerId: goneBuyer.String(), Deleted: true}
	live := &adminpb.AccountReference{AccountId: liveAccount.String(), BuyerId: liveBuyer.String(), DisplayName: "Amy", MaskedEmail: "d***@dev.localhost"}
	want := &adminpb.BatchGetAccountReferencesResponse{References: []*adminpb.AccountReference{gone, live}}
	if !proto.Equal(res.Msg, want) {
		t.Fatalf("by buyer ID = %v", res.Msg)
	}
	res, err = admin.BatchGetAccountReferences(ctx, connect.NewRequest(&adminpb.BatchGetAccountReferencesRequest{
		AccountIds: []string{liveAccount.String(), goneAccount.String()},
	}))
	want = &adminpb.BatchGetAccountReferencesResponse{References: []*adminpb.AccountReference{live, gone}}
	if err != nil || !proto.Equal(res.Msg, want) {
		t.Fatalf("by account ID = %v, %v", res, err)
	}

	session, err := admin.GetSession(ctx, connect.NewRequest(&adminpb.GetSessionRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	admins, err := admin.BatchGetAdmins(ctx, connect.NewRequest(&adminpb.BatchGetAdminsRequest{
		Ids: []string{idfixture.Admin(999).String(), session.Msg.GetAdmin().GetId()},
	}))
	if err != nil || len(admins.Msg.GetAdmins()) != 1 || admins.Msg.GetAdmins()[0].GetEmail() != "dev_ops@dev.localhost" {
		t.Fatalf("admins = %v, %v", admins, err)
	}
}
