package registry

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const (
	contentEvent = "0190a000-0000-7000-8000-0000000000c1"
	contentObj   = "0190a000-0000-7000-8000-0000000000c2"
	contentPost  = "0190a000-0000-7000-8000-0000000000c3"
)

func TestGoldenContentRendering(t *testing.T) {
	const at = `"occurred_at":"2026-11-23T04:30:00Z"`
	posts := "/sellers/20260001/posts"
	cases := []struct {
		typ, params                      string
		zhTitle, zhBody, enTitle, enBody string
		link, agg                        string
	}{
		{"comment_created", `{"event_id":"` + contentEvent + `",` + at + `,"comment_id":"` + contentObj + `","post_id":"` + contentPost + `","store_id":"00000000-0000-7000-800c-000000000007","actor":{"side":"BUYER","id":"00000000-0000-7000-800b-000000000009"}}`,
			"收到新留言", "有人在你的貼文下留言。", "New comment", "Someone commented on your post.", posts, ""},
		{"comment_replied_buyer", `{"event_id":"` + contentEvent + `",` + at + `,"comment_id":"` + contentObj + `","post_id":"` + contentPost + `","store_id":"00000000-0000-7000-800c-000000000007","reply_to":{"side":"BUYER","id":"00000000-0000-7000-800b-000000000009"},"actor":{"side":"STORE","id":"00000000-0000-7000-800c-000000000007"}}`,
			"收到新回覆", "有人回覆了你的留言。", "New reply", "Someone replied to your comment.", posts, ""},
		{"comment_replied_store", `{"event_id":"` + contentEvent + `",` + at + `,"comment_id":"` + contentObj + `","post_id":"` + contentPost + `","store_id":"00000000-0000-7000-800c-000000000007","reply_to":{"side":"STORE","id":"00000000-0000-7000-800c-000000000007"},"actor":{"side":"BUYER","id":"00000000-0000-7000-800b-000000000009"}}`,
			"收到新回覆", "有人回覆了貴店的留言。", "New reply", "Someone replied to your store's comment.", posts, ""},
		{"comment_liked_buyer", `{"event_id":"` + contentEvent + `",` + at + `,"comment_id":"` + contentObj + `","post_id":"` + contentPost + `","store_id":"00000000-0000-7000-800c-000000000007","author":{"side":"BUYER","id":"00000000-0000-7000-800b-000000000009"},"actor":{"side":"STORE","id":"00000000-0000-7000-800c-000000000007"}}`,
			"留言收到讚", "有人對你的留言按讚。", "Your comment got a like", "Someone liked your comment.", posts, "comment_liked_buyer:comment_like:" + contentObj},
		{"comment_liked_store", `{"event_id":"` + contentEvent + `",` + at + `,"comment_id":"` + contentObj + `","post_id":"` + contentPost + `","store_id":"00000000-0000-7000-800c-000000000007","author":{"side":"STORE","id":"00000000-0000-7000-800c-000000000007"},"actor":{"side":"BUYER","id":"00000000-0000-7000-800b-000000000009"}}`,
			"留言收到讚", "有人對貴店的留言按讚。", "Your comment got a like", "Someone liked your store's comment.", posts, "comment_liked_store:comment_like:" + contentObj},
		{"post_liked", `{"event_id":"` + contentEvent + `",` + at + `,"post_id":"` + contentPost + `","store_id":"00000000-0000-7000-800c-000000000007","buyer_id":"00000000-0000-7000-800b-000000000009"}`,
			"貼文收到讚", "有人對你的貼文按讚。", "Your post got a like", "Someone liked your post.", "/sellers/20260001/posts", "post_liked:post_like:" + contentPost},
		{"store_followed", `{"event_id":"` + contentEvent + `",` + at + `,"store_id":"00000000-0000-7000-800c-000000000007","buyer_id":"00000000-0000-7000-800b-000000000009"}`,
			"新的追蹤者", "有買家開始追蹤你的店家。", "New follower", "A buyer started following your store.", "", "store_followed:follow:00000000-0000-7000-800c-000000000007"},
		{"review_created", `{"event_id":"` + contentEvent + `",` + at + `,"review_id":"` + contentObj + `","buyer_id":"00000000-0000-7000-800b-000000000009","store_id":"00000000-0000-7000-800c-000000000007","product_id":"` + contentObj + `"}`,
			"收到新評價", "有買家評價了你的商品。", "New review", "A buyer reviewed your product.", "", ""},
		{"post_published_item", `{"post_id":"` + contentPost + `","store_id":"00000000-0000-7000-800c-000000000007","buyer_id":"00000000-0000-7000-800b-000000000009"}`,
			"追蹤的店家發佈了新貼文", "你追蹤的店家剛發佈了一則貼文。", "A store you follow posted", "A store you follow just published a new post.", "/sellers/20260001/posts", ""},
		{"chat_message_buyer", `{"event_id":"` + contentEvent + `",` + at + `,"conversation_id":"` + contentObj + `","buyer_id":"00000000-0000-7000-800b-000000000009","store_id":"00000000-0000-7000-800c-000000000007"}`,
			"新訊息", "店家傳了一則訊息給你。", "New message", "A store sent you a message.", "/account/messages/00000000-0000-7000-800c-000000000007", ""},
		{"chat_message_store", `{"event_id":"` + contentEvent + `",` + at + `,"conversation_id":"` + contentObj + `","buyer_id":"00000000-0000-7000-800b-000000000009","store_id":"00000000-0000-7000-800c-000000000007"}`,
			"新訊息", "買家傳了一則訊息給你。", "New message", "A buyer sent you a message.", "/seller-center/messages/00000000-0000-7000-800b-000000000009", ""},
		{"product_restocked", `{"event_id":"` + contentEvent + `",` + at + `,"buyer_id":"00000000-0000-7000-800b-000000000009","product_id":"` + contentObj + `","product_name":"Apple","image_key":"public/apple"}`,
			"商品補貨通知", "你關注的「Apple」已補貨。", "Back in stock", "\"Apple\", which you were watching, is back in stock.", "/products/" + contentObj, ""},
	}
	ld := Loaded{StoreCode: 20260001}
	for _, c := range cases {
		e, ok := Lookup(c.typ)
		if !ok {
			t.Fatalf("沒有型別 %s", c.typ)
		}
		for _, l := range []uitext.Locale{uitext.ZhTW, uitext.EN} {
			got, err := e.RenderLoaded(l, []byte(c.params), ld)
			if err != nil {
				t.Errorf("%s/%s：%v", c.typ, l, err)
				continue
			}
			title, body, link := c.zhTitle, c.zhBody, c.link
			if l == uitext.EN {
				title, body = c.enTitle, c.enBody
				if link != "" {
					link = "/en" + link
				}
			}
			if got.Title != title || got.Body != body || got.DeepLink != link || got.AggregationKey != c.agg || got.Locale != l {
				t.Errorf("%s/%s 的輸出\n got  %+v\n want title=%q body=%q link=%q agg=%q", c.typ, l, got, title, body, link, c.agg)
			}
		}
	}
}

func TestStoreCodeLinkIsEmptyWhenTheStoreDoesNotResolve(t *testing.T) {
	for _, name := range []string{"comment_created", "post_liked", "post_published_item"} {
		e, _ := Lookup(name)
		raw, _, _ := e.ExampleParams()
		got, err := e.RenderLoaded(uitext.EN, raw, Loaded{})
		if err != nil || got.DeepLink != "" || got.Title == "" {
			t.Errorf("%s：%+v（%v）", name, got, err)
		}
	}
}

func TestContentLoadResolvesStoreCodesInOneCall(t *testing.T) {
	e, _ := Lookup("comment_created")
	src := &announcementSource{codes: map[ids.StoreID]int64{idfixture.Store(7): 20260001}}
	mk := func(store ids.StoreID) json.RawMessage {
		raw, _ := json.Marshal(CommentCreatedParams{StoreID: store, Actor: exampleBuyerParty})
		return raw
	}
	ld, errs, err := e.Load(context.Background(), src, []json.RawMessage{mk(idfixture.Store(7)), mk(idfixture.Store(8)), mk(idfixture.Store(7))})
	if err != nil || errs[0] != nil || src.calls != 1 {
		t.Fatalf("Load = %+v %v（%v），呼叫 %d 次", ld, errs, err, src.calls)
	}
	if ld[0].StoreCode != 20260001 || ld[1].StoreCode != 0 || ld[2].StoreCode != 20260001 {
		t.Errorf("store_code = %+v", ld)
	}
}

func TestDeepLinkGetsTheLocalePrefixCentrally(t *testing.T) {
	type linkParams struct {
		Link string `json:"link"`
	}
	e := Define(Definition[linkParams]{
		Name: "link_probe", Audiences: []model.Audience{model.AudienceBuyer}, Category: model.CategoryAccount, Presentation: model.PresentationAccount,
		Channels: []model.Channel{model.ChannelInbox}, IdempotencySource: "t", IdempotencyKey: func(p linkParams) string { return p.Link },
		OccurredAt: func(linkParams) time.Time { return exampleAt }, Recipient: func(linkParams) Recipient { return Recipient{AccountID: idfixture.Account(1)} },
		Text: func(l uitext.Locale, _ linkParams) (Content, error) {
			return Content{Title: uitext.TestMessage(l, "t"), Body: uitext.TestMessage(l, "b")}, nil
		},
		DeepLink: func(p linkParams) string { return p.Link },
		Example:  linkParams{Link: "/account/orders/1"},
	})
	for _, c := range []struct {
		l          uitext.Locale
		link, want string
	}{
		{uitext.EN, "/account/orders/1", "/en/account/orders/1"},
		{uitext.ZhTW, "/account/orders/1", "/account/orders/1"},
		{uitext.EN, "", ""},
	} {
		got, err := e.Render(c.l, []byte(`{"link":"`+c.link+`"}`))
		if err != nil || got.DeepLink != c.want {
			t.Errorf("%s %q → %q（%v），預期 %q", c.l, c.link, got.DeepLink, err, c.want)
		}
	}
	prefixed := false
	for _, err := range Validate(Define(Definition[linkParams]{Name: "bad_link", Example: linkParams{Link: "/en/x"}, DeepLink: func(p linkParams) string { return p.Link }})) {
		prefixed = prefixed || strings.Contains(err.Error(), "語系前綴")
	}
	if !prefixed {
		t.Error("範例深連結已帶語系前綴應該被自檢擋下")
	}
}

func TestContentLoadDropsInvalidStoreIDsBeforeTheLookup(t *testing.T) {
	e, _ := Lookup("comment_created")
	src := &announcementSource{codes: map[ids.StoreID]int64{idfixture.Store(7): 20260001}}
	mk := func(store ids.StoreID) json.RawMessage {
		raw, _ := json.Marshal(CommentCreatedParams{StoreID: store, Actor: exampleBuyerParty})
		return raw
	}
	ld, _, err := e.Load(context.Background(), src, []json.RawMessage{mk(ids.StoreID{}), mk(idfixture.Store(7))})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range src.asked {
		if id.IsZero() {
			t.Errorf("StoreCodes 收到不合法的店家號碼 %s", id)
		}
	}
	if ld[0].StoreCode != 0 || ld[1].StoreCode != 20260001 {
		t.Errorf("store_code = %+v", ld)
	}
}

func TestProductRestockedCarriesThePushImageKey(t *testing.T) {
	e, _ := Lookup("product_restocked")
	raw, _, err := e.ExampleParams()
	if err != nil {
		t.Fatal(err)
	}
	got, err := e.Render(uitext.ZhTW, raw)
	if err != nil || got.ImageKey != "public/apple" {
		t.Fatalf("%+v（%v）", got, err)
	}
}

func TestPostPublishedIdempotencyKeyIgnoresTheEventID(t *testing.T) {
	e, _ := Lookup("post_published")
	key := func(event string) string {
		k, err := e.IdempotencyKey([]byte(`{"event_id":"` + event + `","occurred_at":"2026-11-23T04:30:00Z","post_id":"` + contentPost + `","store_id":"00000000-0000-7000-800c-000000000007"}`))
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	if a, b := key(contentEvent), key(contentObj); a != b {
		t.Errorf("兩次發布的冪等鍵不同：%q、%q", a, b)
	}
}
