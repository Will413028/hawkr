//go:build integration

package refusal_test

import (
	"context"
	"testing"

	moneypb "google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/proto"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1alpha1"
)

const sellerProcurementApp = "procurement.v1alpha1.SellerProcurementAppService"

type sellerArgs struct{ publication, response, version, hash string }

func argsOf(s *stage) sellerArgs {
	return sellerArgs{publication: s.publication, response: s.response, version: s.responseVersion, hash: s.hash}
}

func sellerCase(setup func(w *world, t *testing.T, buyer actor) *stage, of func(*sellerArgs) *string, call func(w *world, who actor, in sellerArgs) (proto.Message, error)) caseSetup {
	return func(t *testing.T, w *world) probe {
		theirs := setup(w, t, w.customer(t))
		mine := setup(w, t, w.customer(t))
		target := argsOf(theirs)
		return probe{
			target: *of(&target), absent: newUUID(),
			as: func(_ *testing.T, sent string) (proto.Message, error) {
				in := argsOf(mine)
				*of(&in) = sent
				return call(w, mine.seller, in)
			},
			owner: func(t *testing.T) {
				_, err := call(w, theirs.seller, argsOf(theirs))
				ownerOK(t, err)
			},
			snapshot: w.procurementOf(theirs.buyer.buyer),
			secrets:  []string{theirs.item},
		}
	}
}

func sellerProcurementCases() map[string]caseSetup {
	ctx := context.Background()
	published := func(w *world, t *testing.T, a actor) *stage { return w.published(t, a) }
	quoted := func(w *world, t *testing.T, a actor) *stage { return w.quoted(t, a) }
	publication := func(in *sellerArgs) *string { return &in.publication }
	response := func(in *sellerArgs) *string { return &in.response }
	withdraw := func(w *world, who actor, in sellerArgs) (proto.Message, error) {
		return reply(w.sellerProcurement().WithdrawSellerResponse(ctx, as(who, &pb.WithdrawSellerResponseRequest{
			PublicationId: in.publication, SellerResponseId: in.response, ExpectedSellerResponseVersion: in.version,
		})))
	}
	return map[string]caseSetup{
		key(sellerProcurementApp, "GetSellerPublication", "publication_id"): sellerCase(published, publication, func(w *world, who actor, in sellerArgs) (proto.Message, error) {
			return reply(w.sellerProcurement().GetSellerPublication(ctx, as(who, &pb.GetSellerPublicationRequest{PublicationId: in.publication})))
		}),
		key(sellerProcurementApp, "DeclineRfqPublication", "publication_id"): sellerCase(published, publication, func(w *world, who actor, in sellerArgs) (proto.Message, error) {
			return reply(w.sellerProcurement().DeclineRfqPublication(ctx, as(who, &pb.DeclineRfqPublicationRequest{PublicationId: in.publication})))
		}),
		key(sellerProcurementApp, "SubmitSellerResponse", "publication_id"): sellerCase(published, publication, func(w *world, who actor, in sellerArgs) (proto.Message, error) {
			handling := int32(3)
			twd := func(units int64) *moneypb.Money { return &moneypb.Money{CurrencyCode: "TWD", Units: units} }
			return reply(w.sellerProcurement().SubmitSellerResponse(ctx, as(who, &pb.SubmitSellerResponseRequest{
				PublicationId: in.publication, ClientRequestId: newUUID(), ExpectedPublicationVersion: "1", ExpectedSellerFacingPayloadHash: in.hash,
				Quote: &pb.SellerQuote{
					ResponseType: pb.SellerResponseType_SELLER_RESPONSE_TYPE_MANUAL_QUOTE, OfferedQuantity: 3,
					GoodsAmount: twd(400), ShippingAmount: twd(60), TotalAmount: twd(460), HandlingDays: &handling, ValidDays: 7,
				},
			})))
		}),
		key(sellerProcurementApp, "WithdrawSellerResponse", "publication_id"):     sellerCase(quoted, publication, withdraw),
		key(sellerProcurementApp, "WithdrawSellerResponse", "seller_response_id"): sellerCase(quoted, response, withdraw),
	}
}
