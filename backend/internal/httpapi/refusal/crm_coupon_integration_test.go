//go:build integration

package refusal_test

import (
	"context"
	"testing"
	"time"

	moneypb "google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	couponpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/coupon/v1alpha1"
	crmpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/crm/v1alpha1"
)

const (
	crmApp    = "crm.v1alpha1.CrmAppService"
	couponApp = "coupon.v1alpha1.CouponAppService"
)

type shop struct {
	merchant actor
	customer actor
	tag      string
	tagName  string
}

func (w *world) shop(t *testing.T) shop {
	t.Helper()
	s := shop{merchant: w.merchant(t), customer: w.customer(t), tagName: "標籤" + nonce()}
	w.completedOrder(t, s.customer, s.merchant)
	created, err := w.crmApp().CreateTag(context.Background(), as(s.merchant, &crmpb.CreateTagRequest{StoreId: storeKey(s.merchant), Name: s.tagName}))
	s.tag = ok(t, created, err).GetTag().GetId()
	tagged, err := w.crmApp().AddCustomerTags(context.Background(), as(s.merchant, &crmpb.AddCustomerTagsRequest{
		StoreId: storeKey(s.merchant), BuyerId: buyerKey(s.customer), TagNames: []string{s.tagName},
	}))
	ok(t, tagged, err)
	return s
}

func (w *world) crmOf(s shop) func(*testing.T) string {
	return w.snapshot(
		from("crm.tags WHERE store_id = $1", s.merchant.store),
		from("crm.customers WHERE store_id = $1", s.merchant.store),
		from("crm.customer_tags WHERE store_id = $1", s.merchant.store),
	)
}

type crmArgs struct{ store, buyer, tag string }

func (s shop) args() crmArgs {
	return crmArgs{store: storeKey(s.merchant), buyer: buyerKey(s.customer), tag: s.tag}
}

func crmCase(of func(*crmArgs) *string, absent func() string, call func(w *world, who actor, in crmArgs) (proto.Message, error)) caseSetup {
	return func(t *testing.T, w *world) probe {
		a, b := w.shop(t), w.shop(t)
		theirs := a.args()
		return probe{
			target: *of(&theirs), absent: absent(),
			as: func(_ *testing.T, sent string) (proto.Message, error) {
				in := b.args()
				*of(&in) = sent
				return call(w, b.merchant, in)
			},
			owner: func(t *testing.T) {
				_, err := call(w, a.merchant, a.args())
				ownerOK(t, err)
			},
			snapshot: w.crmOf(a),
			secrets:  []string{a.tagName},
		}
	}
}

func crmCases() map[string]caseSetup {
	ctx := context.Background()
	store := func(in *crmArgs) *string { return &in.store }
	buyer := func(in *crmArgs) *string { return &in.buyer }
	tag := func(in *crmArgs) *string { return &in.tag }
	number := func() string { return missingNumber }

	add := func(w *world, who actor, in crmArgs) (proto.Message, error) {
		return reply(w.crmApp().AddCustomerTags(ctx, as(who, &crmpb.AddCustomerTagsRequest{StoreId: in.store, BuyerId: in.buyer, TagNames: []string{"新增" + nonce()}})))
	}
	get := func(w *world, who actor, in crmArgs) (proto.Message, error) {
		return reply(w.crmApp().GetCustomer(ctx, as(who, &crmpb.GetCustomerRequest{StoreId: in.store, BuyerId: in.buyer})))
	}
	remove := func(w *world, who actor, in crmArgs) (proto.Message, error) {
		return reply(w.crmApp().RemoveCustomerTag(ctx, as(who, &crmpb.RemoveCustomerTagRequest{StoreId: in.store, BuyerId: in.buyer, TagId: in.tag})))
	}
	update := func(w *world, who actor, in crmArgs) (proto.Message, error) {
		return reply(w.crmApp().UpdateCustomer(ctx, as(who, &crmpb.UpdateCustomerRequest{
			StoreId: in.store, Customer: &crmpb.Customer{BuyerId: in.buyer, Type: crmpb.CustomerType_CUSTOMER_TYPE_VIP},
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"type"}},
		})))
	}
	create := func(w *world, who actor, in crmArgs) (proto.Message, error) {
		return reply(w.crmApp().CreateTag(ctx, as(who, &crmpb.CreateTagRequest{StoreId: in.store, Name: "建立" + nonce()})))
	}
	del := func(w *world, who actor, in crmArgs) (proto.Message, error) {
		return reply(w.crmApp().DeleteTag(ctx, as(who, &crmpb.DeleteTagRequest{StoreId: in.store, TagId: in.tag})))
	}
	rename := func(w *world, who actor, in crmArgs) (proto.Message, error) {
		return reply(w.crmApp().UpdateTag(ctx, as(who, &crmpb.UpdateTagRequest{
			StoreId: in.store, Tag: &crmpb.Tag{Id: in.tag, Name: "改名" + nonce()}, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"name"}},
		})))
	}
	list := func(w *world, who actor, in crmArgs) (proto.Message, error) {
		return reply(w.crmApp().ListCustomers(ctx, as(who, &crmpb.ListCustomersRequest{StoreId: in.store, TagId: &in.tag})))
	}
	listTags := func(w *world, who actor, in crmArgs) (proto.Message, error) {
		return reply(w.crmApp().ListTags(ctx, as(who, &crmpb.ListTagsRequest{StoreId: in.store})))
	}
	return map[string]caseSetup{
		key(crmApp, "AddCustomerTags", "store_id"):         crmCase(store, number, add),
		key(crmApp, "AddCustomerTags", "buyer_id"):         crmCase(buyer, number, add),
		key(crmApp, "CreateTag", "store_id"):               crmCase(store, number, create),
		key(crmApp, "DeleteTag", "store_id"):               crmCase(store, number, del),
		key(crmApp, "DeleteTag", "tag_id"):                 crmCase(tag, newUUID, del),
		key(crmApp, "GetCustomer", "store_id"):             crmCase(store, number, get),
		key(crmApp, "GetCustomer", "buyer_id"):             crmCase(buyer, number, get),
		key(crmApp, "ListCustomers", "store_id"):           crmCase(store, number, list),
		key(crmApp, "ListCustomers", "tag_id"):             crmCase(tag, newUUID, list),
		key(crmApp, "ListTags", "store_id"):                crmCase(store, number, listTags),
		key(crmApp, "RemoveCustomerTag", "store_id"):       crmCase(store, number, remove),
		key(crmApp, "RemoveCustomerTag", "buyer_id"):       crmCase(buyer, number, remove),
		key(crmApp, "RemoveCustomerTag", "tag_id"):         crmCase(tag, newUUID, remove),
		key(crmApp, "UpdateCustomer", "store_id"):          crmCase(store, number, update),
		key(crmApp, "UpdateCustomer", "customer.buyer_id"): crmCase(buyer, number, update),
		key(crmApp, "UpdateTag", "store_id"):               crmCase(store, number, rename),
		key(crmApp, "UpdateTag", "tag.id"):                 crmCase(tag, newUUID, rename),
	}
}

func campaignInput(title string, target couponpb.TargetType, buyers ...string) *couponpb.CampaignInput {
	now := time.Now()
	return &couponpb.CampaignInput{
		Title: title, Discount: &couponpb.CampaignInput_Cash{Cash: &couponpb.CashDiscount{Amount: &moneypb.Money{CurrencyCode: "TWD", Units: 50}}},
		ThresholdAmount: &moneypb.Money{CurrencyCode: "TWD", Units: 200}, TargetType: target, DesignatedBuyerIds: buyers,
		StartTime: timestamppb.New(now), EndTime: timestamppb.New(now.Add(24 * time.Hour)),
	}
}

func (w *world) campaignsOf(a actor) func(*testing.T) string {
	return w.snapshot(
		from("coupon.coupon_campaigns WHERE issuer_store_id = $1", a.store),
		from("coupon.coupon_target_accounts WHERE campaign_id IN (SELECT id FROM coupon.coupon_campaigns WHERE issuer_store_id = $1)", a.store),
	)
}

func campaignCase(call func(w *world, who actor, id string) (proto.Message, error)) caseSetup {
	return func(t *testing.T, w *world) probe {
		a, b := w.merchant(t), w.merchant(t)
		title := "券" + nonce()
		created, err := w.couponApp().CreateCampaign(context.Background(), as(a, &couponpb.CreateCampaignRequest{
			Campaign: campaignInput(title, couponpb.TargetType_TARGET_TYPE_ALL),
		}))
		id := ok(t, created, err).GetCampaign().GetCampaign().GetId()
		return probe{
			target: id, absent: newUUID(),
			as: func(_ *testing.T, sent string) (proto.Message, error) { return call(w, b, sent) },
			owner: func(t *testing.T) {
				_, err := call(w, a, id)
				ownerOK(t, err)
			},
			snapshot: w.campaignsOf(a),
			secrets:  []string{title},
		}
	}
}

func couponCases() map[string]caseSetup {
	ctx := context.Background()
	return map[string]caseSetup{
		key(couponApp, "GetCampaign", "campaign_id"): campaignCase(func(w *world, who actor, id string) (proto.Message, error) {
			return reply(w.couponApp().GetCampaign(ctx, as(who, &couponpb.GetCampaignRequest{CampaignId: id})))
		}),
		key(couponApp, "EndCampaign", "campaign_id"): campaignCase(func(w *world, who actor, id string) (proto.Message, error) {
			return reply(w.couponApp().EndCampaign(ctx, as(who, &couponpb.EndCampaignRequest{CampaignId: id})))
		}),
		key(couponApp, "CreateCampaign", "campaign.designated_buyer_ids"): func(t *testing.T, w *world) probe {
			a, b := w.shop(t), w.shop(t)
			create := func(who actor, buyer string) (proto.Message, error) {
				return reply(w.couponApp().CreateCampaign(ctx, as(who, &couponpb.CreateCampaignRequest{
					Campaign: campaignInput("指定券"+nonce(), couponpb.TargetType_TARGET_TYPE_DESIGNATED, buyer),
				})))
			}
			return probe{
				target: buyerKey(a.customer), absent: missingNumber,
				as: func(_ *testing.T, sent string) (proto.Message, error) { return create(b.merchant, sent) },
				owner: func(t *testing.T) {
					_, err := create(a.merchant, buyerKey(a.customer))
					ownerOK(t, err)
				},
				snapshot: w.campaignsOf(a.merchant),
				secrets:  []string{a.tagName},
			}
		},
	}
}
