//go:build integration

package notification

import (
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/notification/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const (
	buyer = pb.NotificationAudience_NOTIFICATION_AUDIENCE_BUYER
	store = pb.NotificationAudience_NOTIFICATION_AUDIENCE_STORE
)

func listAll(t *testing.T, s *stack, account uuid.UUID, audience pb.NotificationAudience, category *pb.NotificationCategory, size int32, lang ...string) (ids []string, totals []int32) {
	t.Helper()
	token := ""
	for range 20 {
		resp, err := s.client.ListInboxItems(t.Context(), as(connect.NewRequest(&pb.ListInboxItemsRequest{Audience: audience, Category: category, PageSize: size, PageToken: token}), account, lang...))
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range resp.Msg.GetItems() {
			ids = append(ids, it.GetId())
		}
		totals = append(totals, resp.Msg.GetTotalSize())
		if token = resp.Msg.GetNextPageToken(); token == "" {
			return ids, totals
		}
	}
	t.Fatal("分頁沒有結束")
	return nil, nil
}

func TestListInboxItemsPaginatesNewestFirstAndTotalFollowsTheFilter(t *testing.T) {
	t.Parallel()
	s := setup(t)
	var want []string
	for i := range 5 {
		typ, params := "buyer_measure_issued", paramsSusp
		if i%2 == 1 {
			typ, params = "buyer_measure_ended", paramsLift
		}
		want = append([]string{s.item(t, idfixture.Account(7), "BUYER", idfixture.Store(0), typ, params, i, nil)}, want...)
	}
	s.item(t, idfixture.Account(8), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, 10, nil)
	s.item(t, idfixture.Account(9), "STORE", idfixture.Store(90), "buyer_measure_issued", paramsSusp, 11, nil)
	s.item(t, idfixture.Account(7), "BUYER", idfixture.Store(0), "retired_type", `{}`, 12, nil)

	for _, size := range []int32{1, 2, 5, 0} {
		ids, totals := listAll(t, s, idfixture.Account(7), buyer, nil, size)
		if !slices.Equal(ids, want) {
			t.Fatalf("size=%d：%v，預期 %v（新到舊、不重複、不遺漏、只有自己的買家列、沒有退場型別）", size, ids, want)
		}
		for _, n := range totals {
			if n != 5 {
				t.Fatalf("size=%d：total_size = %d，預期 5", size, n)
			}
		}
	}

	account := pb.NotificationCategory_NOTIFICATION_CATEGORY_ACCOUNT
	if ids, totals := listAll(t, s, idfixture.Account(7), buyer, &account, 2); !slices.Equal(ids, want) || totals[0] != 5 {
		t.Fatalf("ACCOUNT 篩選：%v %v", ids, totals)
	}
	chat := pb.NotificationCategory_NOTIFICATION_CATEGORY_CHAT
	if ids, totals := listAll(t, s, idfixture.Account(7), buyer, &chat, 2); len(ids) != 0 || totals[0] != 0 {
		t.Fatalf("CHAT 篩選：%v %v，預期沒有列、total_size 0", ids, totals)
	}
}

func TestListInboxItemsRejectsBadRequests(t *testing.T) {
	t.Parallel()
	s := setup(t)
	ctx := t.Context()
	payout := pb.NotificationCategory_NOTIFICATION_CATEGORY_PAYOUT
	unspecified := pb.NotificationCategory_NOTIFICATION_CATEGORY_UNSPECIFIED
	for name, tc := range map[string]struct {
		req   *pb.ListInboxItemsRequest
		field string
	}{
		"沒給受眾": {&pb.ListInboxItemsRequest{}, "audience"},
		"分類不屬於受眾（買家沒有撥款）": {&pb.ListInboxItemsRequest{Audience: buyer, Category: &payout}, "category"},
		"分類是 UNSPECIFIED": {&pb.ListInboxItemsRequest{Audience: buyer, Category: &unspecified}, "category"},
		"筆數是負數":           {&pb.ListInboxItemsRequest{Audience: buyer, PageSize: -1}, "page_size"},
		"page_token 亂寫":   {&pb.ListInboxItemsRequest{Audience: buyer, PageToken: "garbage"}, ""},
	} {
		_, err := s.client.ListInboxItems(ctx, as(connect.NewRequest(tc.req), idfixture.Account(7)))
		if tc.field == "" {
			wantCode(t, err, connect.CodeInvalidArgument)
		} else if got := invalidField(t, err); got != tc.field {
			t.Errorf("%s：欄位 = %q，預期 %q", name, got, tc.field)
		}
	}
	for i := range 3 {
		s.item(t, idfixture.Account(9), "STORE", idfixture.Store(90), "buyer_measure_issued", paramsSusp, i, nil)
		s.item(t, idfixture.Account(9), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, i, nil)
	}
	first, err := s.client.ListInboxItems(ctx, as(connect.NewRequest(&pb.ListInboxItemsRequest{Audience: buyer, PageSize: 1}), idfixture.Account(9)))
	if err != nil || first.Msg.GetNextPageToken() == "" {
		t.Fatal(err)
	}
	account := pb.NotificationCategory_NOTIFICATION_CATEGORY_ACCOUNT
	token := first.Msg.GetNextPageToken()
	for name, c := range map[string]struct {
		account uuid.UUID
		req     *pb.ListInboxItemsRequest
	}{
		"換受眾": {idfixture.Account(9), &pb.ListInboxItemsRequest{Audience: store, PageSize: 1, PageToken: token}},
		"換分類": {idfixture.Account(9), &pb.ListInboxItemsRequest{Audience: buyer, Category: &account, PageSize: 1, PageToken: token}},
		"換帳號": {idfixture.Account(10), &pb.ListInboxItemsRequest{Audience: buyer, PageSize: 1, PageToken: token}},
	} {
		if _, err := s.client.ListInboxItems(ctx, as(connect.NewRequest(c.req), c.account)); err == nil {
			t.Errorf("%s：page_token 不能沿用", name)
		} else {
			wantCode(t, err, connect.CodeInvalidArgument)
		}
	}
}

func TestListInboxItemsRendersTheRequestLocale(t *testing.T) {
	t.Parallel()
	s := setup(t)
	readAt := epoch.Add(time.Hour)
	s.item(t, idfixture.Account(7), "BUYER", idfixture.Store(0), "buyer_measure_ended", paramsLift, 1, &readAt)
	s.item(t, idfixture.Account(7), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, 2, nil)

	get := func(lang string) []*pb.InboxItem {
		resp, err := s.client.ListInboxItems(t.Context(), as(connect.NewRequest(&pb.ListInboxItemsRequest{Audience: buyer}), idfixture.Account(7), lang))
		if err != nil {
			t.Fatal(err)
		}
		return resp.Msg.GetItems()
	}
	zh, en := get("zh-TW"), get("en")
	if len(zh) != 2 || len(en) != 2 {
		t.Fatalf("zh=%d en=%d 則", len(zh), len(en))
	}
	if zh[0].GetTitle() != "帳號已被停權" || en[0].GetTitle() != "Your account has been suspended" {
		t.Fatalf("標題 zh=%q en=%q", zh[0].GetTitle(), en[0].GetTitle())
	}
	if zh[1].GetTitle() != "停權已結束" || en[1].GetTitle() != "A suspension on your account has ended" {
		t.Fatalf("標題 zh=%q en=%q", zh[1].GetTitle(), en[1].GetTitle())
	}
	if zh[0].GetBody() == "" || en[0].GetBody() == zh[0].GetBody() {
		t.Fatalf("內文要依語系：zh=%q en=%q", zh[0].GetBody(), en[0].GetBody())
	}
	if zh[0].GetCategory() != pb.NotificationCategory_NOTIFICATION_CATEGORY_ACCOUNT || zh[0].GetPresentation() != pb.InboxPresentation_INBOX_PRESENTATION_ACCOUNT {
		t.Fatalf("分類 %v 呈現 %v", zh[0].GetCategory(), zh[0].GetPresentation())
	}
	if zh[0].GetRead() || zh[0].ReadTime != nil || !zh[1].GetRead() || !zh[1].GetReadTime().AsTime().Equal(readAt) {
		t.Fatalf("已讀欄位：未讀 %v %v、已讀 %v %v", zh[0].GetRead(), zh[0].ReadTime, zh[1].GetRead(), zh[1].GetReadTime())
	}
	if zh[0].GetDeepLink() != "/account/enforcements/0190a000-0000-7000-8000-000000000001" || zh[0].GetImage() != nil {
		t.Fatalf("停權通知連到那一筆處分、沒有圖：%q %v", zh[0].GetDeepLink(), zh[0].GetImage())
	}
	if !zh[0].GetCreateTime().AsTime().Equal(epoch.Add(2 * time.Minute)) {
		t.Fatalf("create_time = %v", zh[0].GetCreateTime().AsTime())
	}
}

func TestGetUnreadCountCountsOnlyTheCallersUnreadForTheAudience(t *testing.T) {
	t.Parallel()
	s := setup(t)
	readAt := epoch
	s.item(t, idfixture.Account(9), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, 1, nil)
	s.item(t, idfixture.Account(9), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, 2, nil)
	s.item(t, idfixture.Account(9), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, 3, &readAt)
	s.item(t, idfixture.Account(9), "BUYER", idfixture.Store(0), "retired_type", `{}`, 4, nil)
	s.item(t, idfixture.Account(9), "STORE", idfixture.Store(90), "buyer_measure_issued", paramsSusp, 5, nil)
	s.item(t, idfixture.Account(9), "STORE", idfixture.Store(91), "buyer_measure_issued", paramsSusp, 6, nil)
	s.item(t, idfixture.Account(8), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, 7, nil)
	for aud, want := range map[pb.NotificationAudience]int32{buyer: 2, store: 1} {
		resp, err := s.client.GetUnreadCount(t.Context(), as(connect.NewRequest(&pb.GetUnreadCountRequest{Audience: aud}), idfixture.Account(9)))
		if err != nil || resp.Msg.GetUnreadCount() != want {
			t.Fatalf("%v：%v %v，預期 %d", aud, resp.Msg, err, want)
		}
	}
}

func TestMarkInboxItemReadIsOwnerOnlyAndIdempotent(t *testing.T) {
	t.Parallel()
	s := setup(t)
	mine := s.item(t, idfixture.Account(7), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, 1, nil)
	theirs := s.item(t, idfixture.Account(8), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, 1, nil)
	read := func(account uuid.UUID, id string) error {
		_, err := s.client.MarkInboxItemRead(t.Context(), as(connect.NewRequest(&pb.MarkInboxItemReadRequest{Id: id}), account))
		return err
	}
	if err := read(idfixture.Account(7), mine); err != nil {
		t.Fatal(err)
	}
	first := s.count(t, `SELECT count(*) FROM notification.inbox_items WHERE id = $1 AND read_at = $2`, mine, epoch)
	s.now = epoch.Add(time.Hour)
	if err := read(idfixture.Account(7), mine); err != nil {
		t.Fatalf("已讀的再標：%v", err)
	}
	if first != 1 || s.count(t, `SELECT count(*) FROM notification.inbox_items WHERE id = $1 AND read_at = $2`, mine, epoch) != 1 {
		t.Fatal("已讀的再標不能改已讀時間")
	}

	notOwner, missing := read(idfixture.Account(7), theirs), read(idfixture.Account(7), uuid.NewV7().String())
	a, b := errCode(t, notOwner, connect.CodeNotFound), errCode(t, missing, connect.CodeNotFound)
	if a.Message() != b.Message() || errsentence.Of(a) != errsentence.Of(b) || len(a.Details()) != len(b.Details()) {
		t.Fatalf("不是自己的與不存在的回應要完全相同：%v / %v", a, b)
	}
	if s.count(t, `SELECT count(*) FROM notification.inbox_items WHERE id = $1 AND read_at IS NOT NULL`, theirs) != 0 {
		t.Fatal("別人的通知不能被標成已讀")
	}
	if got := invalidField(t, read(idfixture.Account(7), "not-a-uuid")); got != "id" {
		t.Fatalf("欄位 = %q", got)
	}
}

func TestMarkAllInboxItemsReadUpdatesOnlyTheAudience(t *testing.T) {
	t.Parallel()
	s := setup(t)
	readAt := epoch
	s.item(t, idfixture.Account(9), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, 1, nil)
	s.item(t, idfixture.Account(9), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, 2, nil)
	s.item(t, idfixture.Account(9), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, 3, &readAt)
	s.item(t, idfixture.Account(9), "STORE", idfixture.Store(90), "buyer_measure_issued", paramsSusp, 4, nil)
	s.item(t, idfixture.Account(8), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, 5, nil)
	mark := func(aud pb.NotificationAudience) int32 {
		resp, err := s.client.MarkAllInboxItemsRead(t.Context(), as(connect.NewRequest(&pb.MarkAllInboxItemsReadRequest{Audience: aud}), idfixture.Account(9)))
		if err != nil {
			t.Fatal(err)
		}
		return resp.Msg.GetUpdatedCount()
	}
	if n := mark(buyer); n != 2 {
		t.Fatalf("updated_count = %d，預期 2", n)
	}
	if n := mark(buyer); n != 0 {
		t.Fatalf("再呼叫 updated_count = %d，預期 0", n)
	}
	if s.count(t, `SELECT count(*) FROM notification.inbox_items WHERE read_at IS NULL`) != 2 {
		t.Fatal("STORE 受眾與別人的帳號的未讀不能被動到")
	}
	if n := mark(store); n != 1 {
		t.Fatalf("STORE updated_count = %d，預期 1", n)
	}
}

func TestBatchDeleteInboxItemsIsAllOrNothing(t *testing.T) {
	t.Parallel()
	s := setup(t)
	a := s.item(t, idfixture.Account(7), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, 1, nil)
	b := s.item(t, idfixture.Account(7), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, 2, nil)
	c := s.item(t, idfixture.Account(7), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, 3, nil)
	theirs := s.item(t, idfixture.Account(8), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, 4, nil)
	del := func(ids ...string) error {
		_, err := s.client.BatchDeleteInboxItems(t.Context(), as(connect.NewRequest(&pb.BatchDeleteInboxItemsRequest{Ids: ids}), idfixture.Account(7)))
		return err
	}
	rows := func() int { return s.count(t, `SELECT count(*) FROM notification.inbox_items`) }

	wantCode(t, del(a, theirs), connect.CodeNotFound)
	wantCode(t, del(a, uuid.NewV7().String()), connect.CodeNotFound)
	if rows() != 4 {
		t.Fatalf("任何一個不存在或不是自己的，一則都不能刪：剩 %d 列", rows())
	}
	invalidField(t, del())
	invalidField(t, del(a, a))
	many := make([]string, 101)
	for i := range many {
		many[i] = uuid.NewV7().String()
	}
	invalidField(t, del(many...))
	if got := invalidField(t, del("nope")); got != "ids" {
		t.Fatalf("欄位 = %q", got)
	}
	if rows() != 4 {
		t.Fatalf("無效請求不能刪東西：剩 %d 列", rows())
	}
	if err := del(a, b); err != nil {
		t.Fatal(err)
	}
	if rows() != 2 || s.count(t, `SELECT count(*) FROM notification.inbox_items WHERE id IN ($1, $2)`, c, theirs) != 2 {
		t.Fatalf("只該刪 a、b：剩 %d 列", rows())
	}
}

func TestStoreAudienceNeedsACurrentStoreAndIsIsolated(t *testing.T) {
	t.Parallel()
	s := setup(t)
	ctx := t.Context()
	s.item(t, idfixture.Account(9), "STORE", idfixture.Store(90), "buyer_measure_issued", paramsSusp, 1, nil)
	s.item(t, idfixture.Account(9), "STORE", idfixture.Store(89), "buyer_measure_issued", paramsSusp, 2, nil)
	s.item(t, idfixture.Account(9), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, 3, nil)
	s.item(t, idfixture.Account(7), "STORE", idfixture.Store(70), "buyer_measure_issued", paramsSusp, 4, nil)

	for name, call := range map[string]func() error{
		"ListInboxItems": func() error {
			_, err := s.client.ListInboxItems(ctx, as(connect.NewRequest(&pb.ListInboxItemsRequest{Audience: store}), idfixture.Account(7)))
			return err
		},
		"GetUnreadCount": func() error {
			_, err := s.client.GetUnreadCount(ctx, as(connect.NewRequest(&pb.GetUnreadCountRequest{Audience: store}), idfixture.Account(7)))
			return err
		},
		"MarkAllInboxItemsRead": func() error {
			_, err := s.client.MarkAllInboxItemsRead(ctx, as(connect.NewRequest(&pb.MarkAllInboxItemsReadRequest{Audience: store}), idfixture.Account(7)))
			return err
		},
		"GetNotificationPreferences": func() error {
			_, err := s.client.GetNotificationPreferences(ctx, as(connect.NewRequest(&pb.GetNotificationPreferencesRequest{Audience: store}), idfixture.Account(7)))
			return err
		},
		"UpdateNotificationPreference": func() error {
			_, err := s.client.UpdateNotificationPreference(ctx, as(connect.NewRequest(&pb.UpdateNotificationPreferenceRequest{
				Audience: store, Category: pb.NotificationCategory_NOTIFICATION_CATEGORY_ANNOUNCEMENT, Channel: pb.NotificationChannel_NOTIFICATION_CHANNEL_PUSH,
			}), idfixture.Account(7)))
			return err
		},
	} {
		wantCode(t, call(), connect.CodeNotFound)
		_ = name
	}
	if s.count(t, `SELECT count(*) FROM notification.inbox_items WHERE account_id = '00000000-0000-7000-800a-000000000007' AND read_at IS NOT NULL`) != 0 {
		t.Fatal("沒有店時 MarkAll 不能動到任何列")
	}

	ids, totals := listAll(t, s, idfixture.Account(9), store, nil, 0)
	if len(ids) != 1 || totals[0] != 1 {
		t.Fatalf("STORE 受眾只看得到現任店（90）的列：%v %v", ids, totals)
	}
	if ids, _ := listAll(t, s, idfixture.Account(9), buyer, nil, 0); len(ids) != 1 {
		t.Fatalf("BUYER 受眾看不到 STORE 列：%v", ids)
	}
}

func TestPreferencesListOnlyTheDeliveredPairs(t *testing.T) {
	t.Parallel()
	s := setup(t)
	type pair struct {
		c  pb.NotificationCategory
		ch pb.NotificationChannel
	}
	const (
		inbox = pb.NotificationChannel_NOTIFICATION_CHANNEL_INBOX
		push  = pb.NotificationChannel_NOTIFICATION_CHANNEL_PUSH
		email = pb.NotificationChannel_NOTIFICATION_CHANNEL_EMAIL
		acct  = pb.NotificationCategory_NOTIFICATION_CATEGORY_ACCOUNT
		ordC  = pb.NotificationCategory_NOTIFICATION_CATEGORY_ORDER
		ann   = pb.NotificationCategory_NOTIFICATION_CATEGORY_ANNOUNCEMENT
		chatC = pb.NotificationCategory_NOTIFICATION_CATEGORY_CHAT
		payC  = pb.NotificationCategory_NOTIFICATION_CATEGORY_PAYOUT
		aftC  = pb.NotificationCategory_NOTIFICATION_CATEGORY_AFTERSALES
		cmtC  = pb.NotificationCategory_NOTIFICATION_CATEGORY_COMMENT
		likeC = pb.NotificationCategory_NOTIFICATION_CATEGORY_LIKE
		folC  = pb.NotificationCategory_NOTIFICATION_CATEGORY_FOLLOW
		revC  = pb.NotificationCategory_NOTIFICATION_CATEGORY_REVIEW
		procC = pb.NotificationCategory_NOTIFICATION_CATEGORY_PROCUREMENT
		fspC  = pb.NotificationCategory_NOTIFICATION_CATEGORY_FOLLOWED_STORE_POST
		rstC  = pb.NotificationCategory_NOTIFICATION_CATEGORY_RESTOCK
		coupC = pb.NotificationCategory_NOTIFICATION_CATEGORY_COUPON
	)
	both := func(c pb.NotificationCategory) []pair { return []pair{{c, inbox}, {c, push}} }
	join := func(parts ...[]pair) []pair {
		var out []pair
		for _, p := range parts {
			out = append(out, p...)
		}
		return out
	}
	get := func(account uuid.UUID, aud pb.NotificationAudience) map[pair]*pb.PreferenceEntry {
		resp, err := s.client.GetNotificationPreferences(t.Context(), as(connect.NewRequest(&pb.GetNotificationPreferencesRequest{Audience: aud}), account))
		if err != nil {
			t.Fatal(err)
		}
		out := map[pair]*pb.PreferenceEntry{}
		for _, e := range resp.Msg.GetEntries() {
			out[pair{e.GetCategory(), e.GetChannel()}] = e
		}
		if len(out) != len(resp.Msg.GetEntries()) {
			t.Fatalf("entries 有重複：%v", resp.Msg.GetEntries())
		}
		return out
	}
	check := func(name string, got map[pair]*pb.PreferenceEntry, want []pair, locked map[pair]bool) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s的 entries = %v，預期 %v", name, got, want)
		}
		for _, p := range want {
			e := got[p]
			if e == nil {
				t.Fatalf("%s缺 %v：%v", name, p, got)
			}
			if e.GetCanDisable() == locked[p] || !e.GetEnabled() {
				t.Errorf("%s %v：can_disable=%v enabled=%v，預期 can_disable=%v、預設開", name, p, e.GetCanDisable(), e.GetEnabled(), !locked[p])
			}
		}
	}
	b := get(idfixture.Account(9), buyer)
	check("買家", b, join([]pair{{acct, inbox}, {acct, push}, {acct, email}, {ordC, inbox}, {ordC, push}, {ordC, email}, {aftC, inbox}, {aftC, push}, {aftC, email}, {chatC, push}}, both(cmtC), both(likeC), both(fspC), both(rstC), both(coupC), both(ann)),
		map[pair]bool{{acct, inbox}: true, {acct, email}: true, {ordC, inbox}: true, {ordC, email}: true, {aftC, inbox}: true, {aftC, email}: true, {ann, inbox}: true})
	check("店家", get(idfixture.Account(9), store), join([]pair{{acct, inbox}, {acct, push}, {acct, email}, {ordC, inbox}, {ordC, push}, {ordC, email}, {aftC, inbox}, {aftC, push}, {aftC, email}, {payC, inbox}, {payC, push}, {payC, email}, {chatC, push}, {procC, email}},
		both(revC), both(cmtC), both(likeC), both(folC), both(procC), both(ann)),
		map[pair]bool{{acct, inbox}: true, {acct, email}: true, {ordC, inbox}: true, {ordC, email}: true, {aftC, inbox}: true, {aftC, email}: true, {payC, inbox}: true, {payC, email}: true, {ann, inbox}: true})

	update := func(aud pb.NotificationAudience, c pb.NotificationCategory, ch pb.NotificationChannel, enabled bool) (*pb.PreferenceEntry, error) {
		resp, err := s.client.UpdateNotificationPreference(t.Context(), as(connect.NewRequest(&pb.UpdateNotificationPreferenceRequest{Audience: aud, Category: c, Channel: ch, Enabled: enabled}), idfixture.Account(9)))
		if err != nil {
			return nil, err
		}
		return resp.Msg.GetEntry(), nil
	}
	for range 2 {
		e, err := update(buyer, ann, push, false)
		if err != nil || e.GetEnabled() || !e.GetCanDisable() || e.GetCategory() != ann || e.GetChannel() != push {
			t.Fatalf("關公告推播：%v %v", e, err)
		}
	}
	if e := get(idfixture.Account(9), buyer)[pair{ann, push}]; e.GetEnabled() {
		t.Fatal("公告推播應該是關")
	}
	if s.count(t, `SELECT count(*) FROM notification.preference_overrides WHERE account_id = '00000000-0000-7000-800a-000000000009' AND audience = 'BUYER'`) != 1 {
		t.Fatal("關掉之後應有一列覆寫")
	}
	if get(idfixture.Account(9), store)[pair{ann, push}].GetEnabled() != true {
		t.Fatal("買家的偏好不能影響店家受眾")
	}
	if e, err := update(buyer, ann, push, true); err != nil || !e.GetEnabled() {
		t.Fatalf("打開：%v %v", e, err)
	}
	if s.count(t, `SELECT count(*) FROM notification.preference_overrides`) != 0 {
		t.Fatal("設回預設值不該留覆寫列")
	}
	if got := invalidField(t, func() error { _, err := update(buyer, acct, inbox, false); return err }()); got != "enabled" {
		t.Fatalf("欄位 = %q", got)
	}
	invalidField(t, func() error { _, err := update(buyer, ann, inbox, false); return err }())
	if e, err := update(buyer, acct, email, true); err != nil || !e.GetEnabled() || e.GetCanDisable() {
		t.Fatalf("不可關閉的組合打開：%v %v", e, err)
	}
	chat, payout := chatC, payC
	for name, c := range map[string]struct {
		aud pb.NotificationAudience
		cat pb.NotificationCategory
		ch  pb.NotificationChannel
		f   string
	}{
		"公告沒有 email":     {buyer, ann, email, "channel"},
		"沒有型別的分類":        {buyer, chat, inbox, "channel"},
		"店家的 CHAT 沒有收件匣": {store, chat, inbox, "channel"},
		"買家沒有撥款":         {buyer, payout, inbox, "category"},
	} {
		if got := invalidField(t, func() error { _, err := update(c.aud, c.cat, c.ch, false); return err }()); got != c.f {
			t.Errorf("%s：欄位 = %q，預期 %q", name, got, c.f)
		}
	}
	if s.count(t, `SELECT count(*) FROM notification.preference_overrides`) != 0 {
		t.Fatal("被拒絕的設定不能寫入")
	}
}

func TestDeviceTokensRebindToTheCallerAndDeleteOnlyOwn(t *testing.T) {
	t.Parallel()
	s := setup(t)
	ctx := t.Context()
	register := func(account uuid.UUID, token string, app pb.NotificationApp) error {
		_, err := s.client.RegisterDeviceToken(ctx, as(connect.NewRequest(&pb.RegisterDeviceTokenRequest{Token: token, App: app}), account))
		return err
	}
	del := func(account uuid.UUID, token string) error {
		_, err := s.client.DeleteDeviceToken(ctx, as(connect.NewRequest(&pb.DeleteDeviceTokenRequest{Token: token}), account))
		return err
	}
	const buyerApp, sellerApp = pb.NotificationApp_NOTIFICATION_APP_BUYER_APP, pb.NotificationApp_NOTIFICATION_APP_SELLER_APP
	owner := func(token string) (account uuid.UUID, app string, at time.Time) {
		if err := s.db.Pool().QueryRow(ctx, `SELECT account_id, app, last_registered_at FROM notification.device_tokens WHERE token = $1`, token).Scan(&account, &app, &at); err != nil {
			t.Fatal(err)
		}
		return account, app, at
	}

	if err := register(idfixture.Account(7), "tok", buyerApp); err != nil {
		t.Fatal(err)
	}
	if a, app, at := owner("tok"); a != idfixture.Account(7) || app != "BUYER" || !at.Equal(epoch) {
		t.Fatalf("註冊後：%s %s %v", a, app, at)
	}
	s.now = epoch.Add(time.Hour)
	if err := register(idfixture.Account(7), "tok", buyerApp); err != nil {
		t.Fatal(err)
	}
	if _, _, at := owner("tok"); !at.Equal(s.now) || s.count(t, `SELECT count(*) FROM notification.device_tokens`) != 1 {
		t.Fatalf("每次註冊更新最後註冊時間、不新增列：%v", at)
	}
	if err := register(idfixture.Account(8), "tok", sellerApp); err != nil {
		t.Fatal(err)
	}
	if a, app, _ := owner("tok"); a != idfixture.Account(8) || app != "SELLER" || s.count(t, `SELECT count(*) FROM notification.device_tokens`) != 1 {
		t.Fatalf("換帳號登入時改綁給呼叫者：%s %s", a, app)
	}
	if err := del(idfixture.Account(7), "tok"); err != nil {
		t.Fatalf("刪別人的 token 也回成功：%v", err)
	}
	if err := del(idfixture.Account(7), "never-registered"); err != nil {
		t.Fatalf("刪不存在的 token 也回成功：%v", err)
	}
	if a, _, _ := owner("tok"); a != idfixture.Account(8) {
		t.Fatal("別人的 token 不能被刪")
	}
	if err := del(idfixture.Account(8), "tok"); err != nil || s.count(t, `SELECT count(*) FROM notification.device_tokens`) != 0 {
		t.Fatalf("刪自己的 token：%v", err)
	}
	for name, c := range map[string]struct {
		err   error
		field string
	}{
		"空 token":     {register(idfixture.Account(7), "", buyerApp), "token"},
		"token 太長":    {register(idfixture.Account(7), string(make([]byte, 4097)), buyerApp), "token"},
		"沒給 app":      {register(idfixture.Account(7), "x", pb.NotificationApp_NOTIFICATION_APP_UNSPECIFIED), "app"},
		"註銷的 token 空": {del(idfixture.Account(7), ""), "token"},
	} {
		if got := invalidField(t, c.err); got != c.field {
			t.Errorf("%s：欄位 = %q，預期 %q", name, got, c.field)
		}
	}
}

func TestOnlyCustomerAccountsReachTheService(t *testing.T) {
	t.Parallel()
	s := setup(t)
	ctx := t.Context()
	s.item(t, idfixture.Account(7), "BUYER", idfixture.Store(0), "buyer_measure_issued", paramsSusp, 1, nil)

	req := connect.NewRequest(&pb.GetUnreadCountRequest{Audience: buyer})
	_, err := s.client.GetUnreadCount(ctx, req)
	wantCode(t, err, connect.CodeUnauthenticated)

	req = connect.NewRequest(&pb.GetUnreadCountRequest{Audience: buyer})
	req.Header().Set("X-Delegation-Session", "9")
	_, err = s.client.GetUnreadCount(ctx, req)
	wantCode(t, err, connect.CodeUnauthenticated)

	req = connect.NewRequest(&pb.GetUnreadCountRequest{Audience: buyer})
	req.Header().Set("X-Test-Principal", "admin:3")
	req.Header().Set("X-Delegation-Session", "9")
	_, err = s.client.GetUnreadCount(ctx, req)
	wantCode(t, err, connect.CodePermissionDenied)

	if _, err := s.client.GetUnreadCount(ctx, as(connect.NewRequest(&pb.GetUnreadCountRequest{Audience: buyer}), idfixture.Account(7))); err != nil {
		t.Fatal(err)
	}
}

func TestValidationSentencesFollowTheRequestLocale(t *testing.T) {
	t.Parallel()
	s := setup(t)
	for lang, want := range map[string]string{"zh-TW": "受眾", "en": "audience is not valid"} {
		_, err := s.client.ListInboxItems(t.Context(), as(connect.NewRequest(&pb.ListInboxItemsRequest{}), idfixture.Account(7), lang))
		if got := invalidField(t, err); got != "audience" || !strings.Contains(errsentence.Of(err), want) {
			t.Errorf("%s：欄位 %q、錯誤 %v，預期含 %q", lang, got, err, want)
		}
	}
}
