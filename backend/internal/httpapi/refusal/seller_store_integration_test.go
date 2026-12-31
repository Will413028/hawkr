//go:build integration

package refusal_test

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	chatpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/chat/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
)

func (w *world) storePost(t *testing.T, a actor) social.Post {
	t.Helper()
	store, err := w.stack.Seller.Store(context.Background(), a.store)
	store = must(t, store, err)
	post, err := w.stack.Social.CreatePost(context.Background(), store, social.CreatePostInput{Body: "貼文" + nonce(), Publish: true}, nil)
	return must(t, post, err)
}

type blockSource struct {
	id     string
	secret string
}

func blockCase(source func(w *world, t *testing.T, buyer, store actor) blockSource, request func(id string) *pb.BlockBuyerRequest) caseSetup {
	return func(t *testing.T, w *world) probe {
		buyer, a, b := w.customer(t), w.merchant(t), w.merchant(t)
		src := source(w, t, buyer, a)
		block := func(who actor, id string) (proto.Message, error) {
			return reply(w.sellerApp().BlockBuyer(context.Background(), as(who, request(id))))
		}
		return probe{
			target: src.id, absent: newUUID(),
			as: func(_ *testing.T, sent string) (proto.Message, error) { return block(b, sent) },
			owner: func(t *testing.T) {
				_, err := block(a, src.id)
				ownerOK(t, err)
			},
			snapshot: w.snapshot(from("seller.store_blocks WHERE store_id = $1", a.store)),
			secrets:  []string{src.secret},
		}
	}
}

func commentSource(w *world, t *testing.T, buyer, store actor) blockSource {
	t.Helper()
	post := w.storePost(t, store)
	secret := "留言" + nonce()
	comment, err := w.stack.Social.CreateComment(context.Background(), social.Caller{BuyerID: buyer.buyer}, social.CommentInput{PostID: post.ID, Body: secret})
	comment = must(t, comment, err)
	return blockSource{id: comment.ID.String(), secret: secret}
}

func forumSource(w *world, t *testing.T, buyer, store actor) blockSource {
	t.Helper()
	secret := "討論" + nonce()
	entry, err := w.stack.Social.CreateForumEntry(context.Background(), social.Caller{BuyerID: buyer.buyer}, social.ForumInput{StoreID: store.store, Body: secret})
	entry = must(t, entry, err)
	return blockSource{id: entry.ID.String(), secret: secret}
}

func reviewSource(w *world, t *testing.T, buyer, store actor) blockSource {
	t.Helper()
	id, secret := newUUID(), "評價"+nonce()
	w.exec(t, `INSERT INTO review.reviews (id, order_no, order_item_id, buyer_id, store_id, product_id, rating, content, sku_name, price, currency, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, 5, $7, '', 100, 'TWD', now())`, id, "O"+newUUID(), newUUID(), buyer.buyer, store.store, newUUID(), secret)
	return blockSource{id: id, secret: secret}
}

func messageSource(w *world, t *testing.T, buyer, store actor) blockSource {
	t.Helper()
	secret := "詢問" + nonce()
	sent, err := w.chat.SendMessageToStore(context.Background(), as(buyer, &chatpb.SendMessageToStoreRequest{
		StoreId: storeKey(store), RequestId: newUUID(), Content: text(secret),
	}))
	return blockSource{id: ok(t, sent, err).GetMessage().GetId(), secret: secret}
}

func unblockCase(t *testing.T, w *world) probe {
	buyer, a, b := w.customer(t), w.merchant(t), w.merchant(t)
	ctx := context.Background()
	if _, err := w.stack.Seller.BlockBuyer(ctx, a.store, buyer.buyer); err != nil {
		t.Fatal(err)
	}
	unblock := func(who actor, id string) (proto.Message, error) {
		return reply(w.sellerApp().UnblockBuyer(ctx, as(who, &pb.UnblockBuyerRequest{BuyerId: id})))
	}
	return probe{
		target: buyerKey(buyer), absent: missingNumber,
		as: func(_ *testing.T, sent string) (proto.Message, error) { return unblock(b, sent) },
		owner: func(t *testing.T) {
			_, err := unblock(a, buyerKey(buyer))
			ownerOK(t, err)
		},
		snapshot: w.snapshot(from("seller.store_blocks WHERE store_id = $1", a.store)),
		secrets:  []string{w.storeCode(t, a)},
	}
}

func storeImageCase(field string) caseSetup {
	return func(t *testing.T, w *world) probe {
		a, b := w.merchant(t), w.merchant(t)
		ctx := context.Background()
		offered := w.uploads.Public(t, media.Uploader{ID: a.account}, "store-"+nonce()).Token
		update := func(who actor, token string) (proto.Message, error) {
			current, err := w.sellerApp().GetMyStore(ctx, as(who, &pb.GetMyStoreRequest{}))
			if err != nil {
				return nil, err
			}
			msg := &pb.Store{Etag: current.Msg.GetStore().GetEtag()}
			if field == "logo_staged_token" {
				msg.LogoStagedToken = token
			} else {
				msg.CoverStagedToken = token
			}
			return reply(w.sellerApp().UpdateMyStore(ctx, as(who, &pb.UpdateMyStoreRequest{
				Store: msg, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{field}}, RequestId: newUUID(),
			})))
		}
		return probe{
			target: offered, absent: unknownToken(offered),
			as: func(_ *testing.T, sent string) (proto.Message, error) { return update(b, sent) },
			owner: func(t *testing.T) {
				_, err := update(a, offered)
				ownerOK(t, err)
			},
			snapshot: w.snapshot(
				from("seller.stores WHERE store_id = $1", a.store),
				from("media.staged_uploads WHERE uploader_id = $1", a.account),
			),
			secrets: []string{w.storeCode(t, a)},
		}
	}
}

func sellerStoreCases() map[string]caseSetup {
	return map[string]caseSetup{
		key(sellerApp, "BlockBuyer", "comment_id"): blockCase(commentSource, func(id string) *pb.BlockBuyerRequest {
			return &pb.BlockBuyerRequest{Source: &pb.BlockBuyerRequest_CommentId{CommentId: id}}
		}),
		key(sellerApp, "BlockBuyer", "forum_entry_id"): blockCase(forumSource, func(id string) *pb.BlockBuyerRequest {
			return &pb.BlockBuyerRequest{Source: &pb.BlockBuyerRequest_ForumEntryId{ForumEntryId: id}}
		}),
		key(sellerApp, "BlockBuyer", "review_id"): blockCase(reviewSource, func(id string) *pb.BlockBuyerRequest {
			return &pb.BlockBuyerRequest{Source: &pb.BlockBuyerRequest_ReviewId{ReviewId: id}}
		}),
		key(sellerApp, "BlockBuyer", "message_id"): blockCase(messageSource, func(id string) *pb.BlockBuyerRequest {
			return &pb.BlockBuyerRequest{Source: &pb.BlockBuyerRequest_MessageId{MessageId: id}}
		}),
		key(sellerApp, "UnblockBuyer", "buyer_id"):                  unblockCase,
		key(sellerApp, "UpdateMyStore", "store.cover_staged_token"): storeImageCase("cover_staged_token"),
		key(sellerApp, "UpdateMyStore", "store.logo_staged_token"):  storeImageCase("logo_staged_token"),
	}
}
