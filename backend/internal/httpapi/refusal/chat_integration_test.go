//go:build integration

package refusal_test

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/chat/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
)

const chatApp = "chat.v1alpha1.ChatAppService"

func chatCases() map[string]caseSetup {
	return map[string]caseSetup{
		key(chatApp, "GetPresence", "conversation_ids"):                  getPresenceCase,
		key(chatApp, "GetStoreConversationByBuyer", "buyer_id"):          storeConversationByBuyerCase,
		key(chatApp, "GetStorePresence", "conversation_ids"):             getStorePresenceCase,
		key(chatApp, "ListMessages", "conversation_id"):                  listMessagesCase,
		key(chatApp, "MarkConversationRead", "conversation_id"):          markReadCase,
		key(chatApp, "SendMessage", "content.image_staged_token"):        sendImageCase,
		key(chatApp, "SendMessage", "conversation_id"):                   sendMessageCase,
		key(chatApp, "SendMessageToBuyer", "content.image_staged_token"): sendImageToBuyerCase,
		key(chatApp, "SendMessageToBuyer", "buyer_id"):                   sendMessageToBuyerCase,
		key(chatApp, "SendMessageToStore", "content.image_staged_token"): sendImageToStoreCase,
		key(chatApp, "StreamEvents", "cursors"):                          streamEventsCase,
		key(chatApp, "StreamStoreEvents", "cursors"):                     streamStoreEventsCase,
	}
}

type chatting struct {
	conversation, question, answer string
}

func (w *world) talk(t *testing.T, buyer, seller actor) chatting {
	t.Helper()
	ctx := context.Background()
	out := chatting{question: "問題" + nonce(), answer: "回覆" + nonce()}
	asked, err := w.chat.SendMessageToStore(ctx, as(buyer, &pb.SendMessageToStoreRequest{StoreId: strconv.FormatInt(seller.store, 10), RequestId: newUUID(), Content: text(out.question)}))
	out.conversation = ok(t, asked, err).GetMessage().GetConversationId()
	answered, err := w.chat.SendMessage(ctx, as(seller, &pb.SendMessageRequest{ConversationId: out.conversation, RequestId: newUUID(), Content: text(out.answer)}))
	ok(t, answered, err)
	return out
}

func (w *world) conversationsOf(storeIDs ...int64) func(t *testing.T) string {
	var selections []selection
	for _, storeID := range storeIDs {
		selections = append(selections,
			from("im.conversations WHERE store_id = $1", storeID),
			from("im.messages WHERE conversation_id IN (SELECT id FROM im.conversations WHERE store_id = $1)", storeID),
		)
	}
	return w.snapshot(selections...)
}

type conversationCall func(who actor, id string) (proto.Message, error)

func (w *world) conversationProbe(seller, b, owner actor, c chatting, call conversationCall) probe {
	return probe{
		target: c.conversation, absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return call(b, sent) },
		owner: func(t *testing.T) {
			_, err := call(owner, c.conversation)
			succeeds(t, err)
		},
		snapshot: w.conversationsOf(seller.store),
		secrets:  []string{c.question, c.answer},
	}
}

func (w *world) buyerConversationCase(t *testing.T, call conversationCall) probe {
	t.Helper()
	a, b, seller := w.customer(t), w.customer(t), w.merchant(t)
	return w.conversationProbe(seller, b, a, w.talk(t, a, seller), call)
}

func getPresenceCase(t *testing.T, w *world) probe {
	return w.buyerConversationCase(t, func(who actor, id string) (proto.Message, error) {
		return reply(w.chat.GetPresence(context.Background(), as(who, &pb.GetPresenceRequest{ConversationIds: []string{id}})))
	})
}

func getStorePresenceCase(t *testing.T, w *world) probe {
	buyer, a, b := w.customer(t), w.merchant(t), w.merchant(t)
	return w.conversationProbe(a, b, a, w.talk(t, buyer, a), func(who actor, id string) (proto.Message, error) {
		return reply(w.chat.GetStorePresence(context.Background(), as(who, &pb.GetStorePresenceRequest{ConversationIds: []string{id}})))
	})
}

func listMessagesCase(t *testing.T, w *world) probe {
	return w.buyerConversationCase(t, func(who actor, id string) (proto.Message, error) {
		return reply(w.chat.ListMessages(context.Background(), as(who, &pb.ListMessagesRequest{ConversationId: id})))
	})
}

func markReadCase(t *testing.T, w *world) probe {
	return w.buyerConversationCase(t, func(who actor, id string) (proto.Message, error) {
		return reply(w.chat.MarkConversationRead(context.Background(), as(who, &pb.MarkConversationReadRequest{ConversationId: id, UptoSeq: 2})))
	})
}

func (w *world) send(who actor, conversation string, content *pb.MessageContent) (*connect.Response[pb.SendMessageResponse], error) {
	return w.chat.SendMessage(context.Background(), as(who, &pb.SendMessageRequest{ConversationId: conversation, RequestId: newUUID(), Content: content}))
}

func sendMessageCase(t *testing.T, w *world) probe {
	return w.buyerConversationCase(t, func(who actor, id string) (proto.Message, error) {
		return reply(w.send(who, id, text("插話")))
	})
}

func imageContent(token string) *pb.MessageContent {
	return &pb.MessageContent{Content: &pb.MessageContent_ImageStagedToken{ImageStagedToken: token}}
}

func (w *world) chatImage(t *testing.T, a actor) string {
	t.Helper()
	return w.uploads.Public(t, media.Uploader{AccountID: a.account}, "chat-"+nonce()).Token
}

func tokenProbe(token string, snapshot func(t *testing.T) string, mine, theirs func(sent string) (proto.Message, error)) probe {
	return probe{
		target: token, absent: unknownToken(token),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return theirs(sent) },
		owner: func(t *testing.T) {
			_, err := mine(token)
			succeeds(t, err)
		},
		snapshot: snapshot,
	}
}

func sendImageCase(t *testing.T, w *world) probe {
	a, b, sellerA, sellerB := w.customer(t), w.customer(t), w.merchant(t), w.merchant(t)
	mine, theirs := w.talk(t, a, sellerA), w.talk(t, b, sellerB)
	return tokenProbe(w.chatImage(t, a), w.conversationsOf(sellerA.store, sellerB.store),
		func(sent string) (proto.Message, error) {
			return reply(w.send(a, mine.conversation, imageContent(sent)))
		},
		func(sent string) (proto.Message, error) {
			return reply(w.send(b, theirs.conversation, imageContent(sent)))
		})
}

func sendImageToStoreCase(t *testing.T, w *world) probe {
	a, b, seller := w.customer(t), w.customer(t), w.merchant(t)
	send := func(who actor, sent string) (proto.Message, error) {
		return reply(w.chat.SendMessageToStore(context.Background(), as(who, &pb.SendMessageToStoreRequest{StoreId: strconv.FormatInt(seller.store, 10), RequestId: newUUID(), Content: imageContent(sent)})))
	}
	return tokenProbe(w.chatImage(t, a), w.conversationsOf(seller.store),
		func(sent string) (proto.Message, error) { return send(a, sent) },
		func(sent string) (proto.Message, error) { return send(b, sent) })
}

func sendImageToBuyerCase(t *testing.T, w *world) probe {
	buyerA, buyerB, a, b := w.customer(t), w.customer(t), w.merchant(t), w.merchant(t)
	w.talk(t, buyerA, a)
	w.talk(t, buyerB, b)
	send := func(who, buyer actor, sent string) (proto.Message, error) {
		return reply(w.chat.SendMessageToBuyer(context.Background(), as(who, &pb.SendMessageToBuyerRequest{BuyerId: strconv.FormatInt(buyer.buyer, 10), RequestId: newUUID(), Content: imageContent(sent)})))
	}
	return tokenProbe(w.chatImage(t, a), w.conversationsOf(a.store, b.store),
		func(sent string) (proto.Message, error) { return send(a, buyerA, sent) },
		func(sent string) (proto.Message, error) { return send(b, buyerB, sent) })
}

func sendMessageToBuyerCase(t *testing.T, w *world) probe {
	buyer, a, b := w.customer(t), w.merchant(t), w.merchant(t)
	c := w.talk(t, buyer, a)
	send := func(who actor, buyerID string) (proto.Message, error) {
		return reply(w.chat.SendMessageToBuyer(context.Background(), as(who, &pb.SendMessageToBuyerRequest{BuyerId: buyerID, RequestId: newUUID(), Content: text("插話")})))
	}
	id := strconv.FormatInt(buyer.buyer, 10)
	return probe{
		target: id, absent: missingNumber,
		as: func(_ *testing.T, sent string) (proto.Message, error) { return send(b, sent) },
		owner: func(t *testing.T) {
			_, err := send(a, id)
			succeeds(t, err)
		},
		snapshot: w.conversationsOf(a.store, b.store),
		secrets:  []string{c.conversation, c.question, c.answer},
	}
}

func storeConversationByBuyerCase(t *testing.T, w *world) probe {
	buyer, a, b := w.customer(t), w.merchant(t), w.merchant(t)
	c := w.talk(t, buyer, a)
	get := func(who actor, buyerID string) (proto.Message, error) {
		return reply(w.chat.GetStoreConversationByBuyer(context.Background(), as(who, &pb.GetStoreConversationByBuyerRequest{BuyerId: buyerID})))
	}
	id := strconv.FormatInt(buyer.buyer, 10)
	return probe{
		target: id, absent: missingNumber,
		as: func(_ *testing.T, sent string) (proto.Message, error) { return get(b, sent) },
		owner: func(t *testing.T) {
			_, err := get(a, id)
			succeeds(t, err)
		},
		snapshot: w.conversationsOf(a.store),
		secrets:  []string{c.conversation, c.question},
	}
}

type eventStream[T any] interface {
	Receive() bool
	Msg() *T
	Err() error
	Close() error
}

func backlog[T any](t *testing.T, cancel context.CancelFunc, stream eventStream[T], event func(*T) *pb.ChatEvent) (proto.Message, error) {
	t.Helper()
	defer func() { _ = stream.Close() }()
	out := &structpb.ListValue{}
	for stream.Receive() {
		got := event(stream.Msg())
		ready := got.GetReady()
		if ready != nil {
			ready.MaxLifetime = nil
		}
		b, err := protojson.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		out.Values = append(out.Values, structpb.NewStringValue(string(b)))
		if ready != nil {
			cancel()
			return out, nil
		}
	}
	if err := stream.Err(); err != nil {
		return nil, err
	}
	t.Fatalf("串流在 ready 之前結束：%v", out)
	return nil, nil
}

type streamCall func(t *testing.T, who actor, conversation string) (proto.Message, error)

func streamProbe(b, owner actor, c chatting, snapshot func(t *testing.T) string, call streamCall) probe {
	return probe{
		target: c.conversation, absent: newUUID(),
		as: func(t *testing.T, sent string) (proto.Message, error) { return call(t, b, sent) },
		owner: func(t *testing.T) {
			got, err := call(t, owner, c.conversation)
			succeeds(t, err)
			if shown := render(t, got); !strings.Contains(shown, c.question) || !strings.Contains(shown, c.answer) {
				t.Errorf("甲自己要收得到訊息：%s", shown)
			}
		},
		snapshot: snapshot,
		secrets:  []string{c.question, c.answer},
	}
}

func streamEventsCase(t *testing.T, w *world) probe {
	a, b, seller := w.customer(t), w.customer(t), w.merchant(t)
	return streamProbe(b, a, w.talk(t, a, seller), w.conversationsOf(seller.store), func(t *testing.T, who actor, id string) (proto.Message, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		stream, err := w.chat.StreamEvents(ctx, as(who, &pb.StreamEventsRequest{Cursors: map[string]int64{id: 0}}))
		if err != nil {
			return nil, err
		}
		return backlog[pb.StreamEventsResponse](t, cancel, stream, (*pb.StreamEventsResponse).GetEvent)
	})
}

func streamStoreEventsCase(t *testing.T, w *world) probe {
	buyer, a, b := w.customer(t), w.merchant(t), w.merchant(t)
	return streamProbe(b, a, w.talk(t, buyer, a), w.conversationsOf(a.store), func(t *testing.T, who actor, id string) (proto.Message, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		stream, err := w.chat.StreamStoreEvents(ctx, as(who, &pb.StreamStoreEventsRequest{Cursors: map[string]int64{id: 0}}))
		if err != nil {
			return nil, err
		}
		return backlog[pb.StreamStoreEventsResponse](t, cancel, stream, (*pb.StreamStoreEventsResponse).GetEvent)
	})
}
