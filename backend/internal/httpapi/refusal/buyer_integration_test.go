//go:build integration

package refusal_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1alpha1"
	chatpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/chat/v1alpha1"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/testkit/orderfixture"
)

const buyerApp = "buyer.v1alpha1.BuyerAppService"

func buyerCases() map[string]caseSetup {
	return map[string]caseSetup{
		key(buyerApp, "BlockAuthor", "message_id"):                    blockAuthorCase,
		key(buyerApp, "DeleteAddress", "id"):                          deleteAddressCase,
		key(buyerApp, "GetAddress", "id"):                             getAddressCase,
		key(buyerApp, "ListSpendingRecords", "store_id"):              listSpendingRecordsCase,
		key(buyerApp, "UnblockBuyer", "buyer_id"):                     unblockBuyerCase,
		key(buyerApp, "UpdateAddress", "address.id"):                  updateAddressCase,
		key(buyerApp, "UpdateProfile", "profile.avatar_staged_token"): updateAvatarCase,
	}
}

func (w *world) address(t *testing.T, a actor, receiver string) *pb.Address {
	t.Helper()
	res, err := w.buyer.CreateAddress(context.Background(), as(a, &pb.CreateAddressRequest{Address: &pb.Address{
		ReceiverName: receiver, ReceiverPhone: "0912345678",
		PostalAddress: &commonpb.PostalAddress{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000010", AddressLines: []string{receiver + "路一號"}},
	}}))
	return ok(t, res, err).GetAddress()
}

func (w *world) addressesOf(buyerID int64) func(t *testing.T) string {
	return w.snapshot(from("buyer.shipping_addresses WHERE buyer_id = $1", buyerID))
}

func addressProbe(t *testing.T, w *world, call func(who actor, id string, address *pb.Address) (proto.Message, error)) probe {
	t.Helper()
	a, b := w.customer(t), w.merchant(t)
	receiver := "甲" + nonce()
	address := w.address(t, a, receiver)
	return probe{
		target: address.GetId(), absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return call(b, sent, address) },
		owner: func(t *testing.T) {
			if _, err := call(a, address.GetId(), address); err != nil {
				t.Fatalf("甲自己的呼叫要成功：%v", err)
			}
		},
		snapshot: w.addressesOf(a.buyer),
		secrets:  []string{receiver},
	}
}

func getAddressCase(t *testing.T, w *world) probe {
	return addressProbe(t, w, func(who actor, id string, _ *pb.Address) (proto.Message, error) {
		return reply(w.buyer.GetAddress(context.Background(), as(who, &pb.GetAddressRequest{Id: id})))
	})
}

func deleteAddressCase(t *testing.T, w *world) probe {
	return addressProbe(t, w, func(who actor, id string, address *pb.Address) (proto.Message, error) {
		return reply(w.buyer.DeleteAddress(context.Background(), as(who, &pb.DeleteAddressRequest{Id: id, Etag: address.GetEtag()})))
	})
}

func updateAddressCase(t *testing.T, w *world) probe {
	return addressProbe(t, w, func(who actor, id string, address *pb.Address) (proto.Message, error) {
		return reply(w.buyer.UpdateAddress(context.Background(), as(who, &pb.UpdateAddressRequest{
			Address:    &pb.Address{Id: id, Etag: address.GetEtag(), ReceiverName: "改過的收件人"},
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"receiver_name"}},
		})))
	})
}

func listSpendingRecordsCase(t *testing.T, w *world) probe {
	a, b, seller := w.customer(t), w.merchant(t), w.merchant(t)
	if _, err := orderfixture.Insert(context.Background(), w.d, orderfixture.Order{
		StoreID: seller.store, BuyerID: a.buyer, Payable: 4321, CompletedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	orderNo := w.text(t, "SELECT order_no FROM ordering.orders WHERE buyer_id = $1", a.buyer)
	list := func(who actor, storeID string) (proto.Message, error) {
		return reply(w.buyer.ListSpendingRecords(context.Background(), as(who, &pb.ListSpendingRecordsRequest{StoreId: storeID})))
	}
	store := strconv.FormatInt(seller.store, 10)
	return probe{
		target: store, absent: missingNumber,
		as: func(_ *testing.T, sent string) (proto.Message, error) { return list(b, sent) },
		owner: func(t *testing.T) {
			res, err := w.buyer.ListSpendingRecords(context.Background(), as(a, &pb.ListSpendingRecordsRequest{StoreId: store}))
			if got := ok(t, res, err).GetRecords(); len(got) != 1 || got[0].GetOrderNumber() != orderNo {
				t.Fatalf("甲的消費紀錄 = %v", got)
			}
		},
		snapshot: w.snapshot(from("ordering.orders WHERE buyer_id = $1", a.buyer)),
		secrets:  []string{orderNo},
	}
}

func unblockBuyerCase(t *testing.T, w *world) probe {
	a, b, blocked := w.customer(t), w.merchant(t), w.customer(t)
	if _, err := w.stack.Buyer.BlockBuyer(context.Background(), a.buyer, blocked.buyer); err != nil {
		t.Fatal(err)
	}
	unblock := func(who actor, id string) (proto.Message, error) {
		return reply(w.buyer.UnblockBuyer(context.Background(), as(who, &pb.UnblockBuyerRequest{BuyerId: id})))
	}
	target := strconv.FormatInt(blocked.buyer, 10)
	return probe{
		target: target, absent: missingNumber,
		as: func(_ *testing.T, sent string) (proto.Message, error) { return unblock(b, sent) },
		owner: func(t *testing.T) {
			res, err := w.buyer.UnblockBuyer(context.Background(), as(a, &pb.UnblockBuyerRequest{BuyerId: target}))
			if !ok(t, res, err).GetChanged() {
				t.Fatal("甲解除自己的封鎖要真的解除")
			}
		},
		snapshot: w.snapshot(from("buyer.blocked_buyers WHERE blocker_buyer_id = $1", a.buyer)),
	}
}

func text(content string) *chatpb.MessageContent {
	return &chatpb.MessageContent{Content: &chatpb.MessageContent_Text{Text: content}}
}

func blockAuthorCase(t *testing.T, w *world) probe {
	a, b, seller := w.customer(t), w.merchant(t), w.merchant(t)
	ctx := context.Background()
	question, err := w.chat.SendMessageToStore(ctx, as(a, &chatpb.SendMessageToStoreRequest{
		StoreId: strconv.FormatInt(seller.store, 10), RequestId: newUUID(), Content: text("請問有貨嗎"),
	}))
	conversation := ok(t, question, err).GetMessage().GetConversationId()
	secret := "店家回覆" + nonce()
	answered, err := w.chat.SendMessage(ctx, as(seller, &chatpb.SendMessageRequest{ConversationId: conversation, RequestId: newUUID(), Content: text(secret)}))
	message := ok(t, answered, err).GetMessage().GetId()
	block := func(who actor, id string) (proto.Message, error) {
		return reply(w.buyer.BlockAuthor(context.Background(), as(who, &pb.BlockAuthorRequest{Source: &pb.BlockAuthorRequest_MessageId{MessageId: id}})))
	}
	return probe{
		target: message, absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return block(b, sent) },
		owner: func(t *testing.T) {
			if _, err := block(a, message); err != nil {
				t.Fatalf("甲自己的呼叫要成功：%v", err)
			}
		},
		snapshot: w.snapshot(
			from("buyer.blocked_stores WHERE blocker_buyer_id = $1", a.buyer),
			from("buyer.blocked_buyers WHERE blocker_buyer_id = $1", a.buyer),
			from("im.messages WHERE id::text = $1", message),
		),
		secrets: []string{secret},
	}
}

func updateAvatarCase(t *testing.T, w *world) probe {
	a, b := w.customer(t), w.merchant(t)
	token := w.uploads.Public(t, media.Uploader{AccountID: a.account}, "avatar-"+nonce()).Token
	update := func(who actor, staged string) (proto.Message, error) {
		current, err := w.buyer.GetProfile(context.Background(), as(who, &pb.GetProfileRequest{}))
		if err != nil {
			return nil, err
		}
		return reply(w.buyer.UpdateProfile(context.Background(), as(who, &pb.UpdateProfileRequest{
			Profile:    &pb.Profile{Etag: current.Msg.GetProfile().GetEtag(), AvatarStagedToken: staged},
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"avatar_staged_token"}},
		})))
	}
	return probe{
		target: token, absent: unknownToken(token),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return update(b, sent) },
		owner: func(t *testing.T) {
			if _, err := update(a, token); err != nil {
				t.Fatalf("甲自己的呼叫要成功：%v", err)
			}
		},
		snapshot: w.snapshot(from("buyer.buyers WHERE buyer_id = $1", a.buyer)),
	}
}
