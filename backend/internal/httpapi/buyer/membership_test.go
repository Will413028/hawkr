package buyer

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/buyer/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeOrders struct {
	summaries []MerchantSummary
	records   map[ids.StoreID][]SpendingRecord
	calls     int
	stuck     bool
}

func (f *fakeOrders) MerchantSummary(context.Context, ids.BuyerID) ([]MerchantSummary, error) {
	return append([]MerchantSummary(nil), f.summaries...), nil
}

func (f *fakeOrders) SpendingRecords(_ context.Context, _ ids.BuyerID, storeID ids.StoreID, after *SpendingPosition, size int) (SpendingPage, error) {
	f.calls++
	if f.stuck {
		return SpendingPage{Next: &SpendingPosition{}}, nil
	}
	all := f.records[storeID]
	start := 0
	if after != nil {
		raw := after.ID.UUID()
		start = int(raw[14])<<8 | int(raw[15])
	}
	end := min(start+size, len(all))
	page := SpendingPage{Records: all[start:end]}
	if end < len(all) {
		var id uuid.UUID
		id[14], id[15] = byte(end>>8), byte(end)
		page.Next = &SpendingPosition{ID: ids.From[ids.OrderID](id)}
	}
	return page, nil
}

type fakeCRM struct{}

func (fakeCRM) VIPStatuses(context.Context, ids.BuyerID, []ids.StoreID) (map[ids.StoreID]bool, error) {
	return map[ids.StoreID]bool{}, nil
}

func membershipFixture(t *testing.T, orders *fakeOrders, stores []seller.StoreCard) (*App, context.Context) {
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(1)})
	return mustApp(t, fakeModule{profile: model.Profile{BuyerID: idfixture.Buyer(7), AccountID: idfixture.Account(1)}}, rpc.Images{}, Ports{Orders: orders, Stores: fakeStores{cards: stores}, CRM: fakeCRM{}}, testStats(&countedRatings{})), ctx
}

func TestMemberCardsSpentOrderAndEqualTotalsPaging(t *testing.T) {
	orders := &fakeOrders{summaries: []MerchantSummary{{StoreID: idfixture.Store(1), Spent: 30}, {StoreID: idfixture.Store(3), Spent: 10}, {StoreID: idfixture.Store(2), Spent: 50, Refunded: 20}, {StoreID: idfixture.Store(4), Spent: 40, Refunded: 10}}}
	h, ctx := membershipFixture(t, orders, []seller.StoreCard{openStoreCard(idfixture.Store(1), "a", ""), openStoreCard(idfixture.Store(2), "b", ""), openStoreCard(idfixture.Store(3), "c", ""), openStoreCard(idfixture.Store(4), "d", "")})
	want := []string{idfixture.Store(4).String(), idfixture.Store(2).String(), idfixture.Store(1).String(), idfixture.Store(3).String()}
	wantSpent := map[string]int64{idfixture.Store(4).String(): 30, idfixture.Store(2).String(): 30, idfixture.Store(1).String(): 30, idfixture.Store(3).String(): 10}
	var got []string
	var token string
	for range want {
		resp, err := h.ListMemberCards(declared(ctx, "ListMemberCards"), connect.NewRequest(&pb.ListMemberCardsRequest{PageSize: 1, PageToken: token}))
		if err != nil || len(resp.Msg.GetMemberCards()) != 1 {
			t.Fatalf("page=%v err=%v", resp, err)
		}
		card := resp.Msg.GetMemberCards()[0]
		if !proto.Equal(card.GetTotalSpent(), usd(wantSpent[card.GetStore().GetId()])) {
			t.Fatalf("card %s total_spent=%v", card.GetStore().GetId(), card.GetTotalSpent())
		}
		got = append(got, card.GetStore().GetId())
		token = resp.Msg.GetNextPageToken()
	}
	if token != "" || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got=%v token=%q want=%v", got, token, want)
	}
}

func TestSpendingRecordsWalkAndKeyset(t *testing.T) {
	base := time.Date(2026, 9, 29, 0, 0, 0, 0, time.UTC)
	all := make([]SpendingRecord, 201)
	for i := range all {
		all[i] = SpendingRecord{OrderNo: fmt.Sprintf("O%03d", i), OrderTime: base.Add(time.Duration(i%3) * time.Hour), Amount: 10, Refunded: 2, CouponApplied: i%2 == 0}
	}
	orders := &fakeOrders{records: map[ids.StoreID][]SpendingRecord{idfixture.Store(3): all, idfixture.Store(4): all[:1]}}
	h, ctx := membershipFixture(t, orders, nil)
	var token string
	var got []string
	for range 3 {
		resp, err := h.ListSpendingRecords(declared(ctx, "ListSpendingRecords"), connect.NewRequest(&pb.ListSpendingRecordsRequest{StoreId: idfixture.Store(3).String(), PageSize: 100, PageToken: token}))
		if err != nil {
			t.Fatal(err)
		}
		if !proto.Equal(resp.Msg.GetTotalSpent(), usd(2010)) || !proto.Equal(resp.Msg.GetTotalRefunded(), usd(402)) {
			t.Fatalf("totals=%v/%v", resp.Msg.GetTotalSpent(), resp.Msg.GetTotalRefunded())
		}
		for _, row := range resp.Msg.GetRecords() {
			if !proto.Equal(row.GetAmount(), usd(10)) || !proto.Equal(row.GetRefundedAmount(), usd(2)) {
				t.Fatalf("record %s amount=%v refunded=%v", row.GetOrderNumber(), row.GetAmount(), row.GetRefundedAmount())
			}
			got = append(got, row.GetOrderNumber())
		}
		token = resp.Msg.GetNextPageToken()
	}
	if orders.calls != 9 || token != "" || len(got) != 201 {
		t.Fatalf("calls=%d count=%d token=%q", orders.calls, len(got), token)
	}
	seen := map[string]bool{}
	for _, id := range got {
		if seen[id] {
			t.Fatalf("repeated %s", id)
		}
		seen[id] = true
	}
	want := append([]SpendingRecord(nil), all...)
	sort.Slice(want, func(i, j int) bool { return recordLess(want[i], want[j]) })
	for i, row := range want {
		if got[i] != row.OrderNo {
			t.Fatalf("order at %d=%q want=%q", i, got[i], row.OrderNo)
		}
	}
	first, err := h.ListSpendingRecords(declared(ctx, "ListSpendingRecords"), connect.NewRequest(&pb.ListSpendingRecordsRequest{StoreId: idfixture.Store(3).String(), PageSize: 1}))
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.ListSpendingRecords(declared(ctx, "ListSpendingRecords"), connect.NewRequest(&pb.ListSpendingRecordsRequest{StoreId: idfixture.Store(4).String(), PageToken: first.Msg.GetNextPageToken()}))
	if err == nil || !strings.Contains(err.Error(), "page_token") {
		t.Fatalf("cross-store token: %v", err)
	}
}

func TestSpendingRecordsRejectsACursorThatReturnsNothing(t *testing.T) {
	orders := &fakeOrders{stuck: true}
	h, ctx := membershipFixture(t, orders, nil)
	_, err := h.ListSpendingRecords(declared(ctx, "ListSpendingRecords"), connect.NewRequest(&pb.ListSpendingRecordsRequest{StoreId: idfixture.Store(3).String()}))
	if apperr.KindOf(err) != apperr.KindUnavailable || orders.calls != 1 {
		t.Fatalf("empty page with a next cursor: calls = %d, err = %v", orders.calls, err)
	}
}

func TestMembershipFailsWhenTheStoreCurrencyCannotBeRead(t *testing.T) {
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(1)})
	orders := &fakeOrders{
		summaries: []MerchantSummary{{StoreID: idfixture.Store(1), Spent: 30}},
		records:   map[ids.StoreID][]SpendingRecord{idfixture.Store(3): {{OrderNo: "O1", OrderTime: time.Now(), Amount: 1}}},
	}
	stores := fakeStores{cards: []seller.StoreCard{openStoreCard(idfixture.Store(1), "a", "")}, currencyErr: errors.New("seller 無回應")}
	h := mustApp(t, fakeModule{profile: model.Profile{BuyerID: idfixture.Buyer(7), AccountID: idfixture.Account(1)}}, rpc.Images{}, Ports{Orders: orders, Stores: stores, CRM: fakeCRM{}}, testStats(&countedRatings{}))
	if _, err := h.ListMemberCards(declared(ctx, "ListMemberCards"), connect.NewRequest(&pb.ListMemberCardsRequest{})); apperr.KindOf(err) != apperr.KindUnavailable {
		t.Fatalf("member cards: %v", err)
	}
	if _, err := h.ListSpendingRecords(declared(ctx, "ListSpendingRecords"), connect.NewRequest(&pb.ListSpendingRecordsRequest{StoreId: idfixture.Store(3).String()})); apperr.KindOf(err) != apperr.KindUnavailable {
		t.Fatalf("spending records: %v", err)
	}
}

func TestSpendingRecordsOfAMissingStoreLookLikeAStoreNeverBoughtFrom(t *testing.T) {
	ctx := rpc.WithPrincipal(context.Background(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: idfixture.Account(1)})
	answer := func(stores fakeStores) (*pb.ListSpendingRecordsResponse, error) {
		h := mustApp(t, fakeModule{profile: model.Profile{BuyerID: idfixture.Buyer(7), AccountID: idfixture.Account(1)}}, rpc.Images{}, Ports{Orders: &fakeOrders{}, Stores: stores, CRM: fakeCRM{}}, testStats(&countedRatings{}))
		resp, err := h.ListSpendingRecords(declared(ctx, "ListSpendingRecords"), connect.NewRequest(&pb.ListSpendingRecordsRequest{StoreId: idfixture.Store(3).String()}))
		if err != nil {
			return nil, err
		}
		return resp.Msg, nil
	}
	missing, err := answer(fakeStores{currencyErr: apperr.DeveloperOnly(apperr.KindNotFound, "no such store")})
	if err != nil {
		t.Fatalf("不存在的店：%v", err)
	}
	if len(missing.GetRecords()) != 0 || missing.GetTotalSpent().GetCurrencyCode() != "TWD" || missing.GetTotalSpent().GetUnits() != 0 || missing.GetTotalRefunded().GetUnits() != 0 {
		t.Fatalf("不存在的店要回空清單與零金額：%v", missing)
	}
}
