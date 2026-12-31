//go:build integration

package refusal_test

import (
	"context"
	"fmt"
	"testing"

	moneypb "google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/proto"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
)

type parcel struct {
	merchant    actor
	option      string
	optionEtag  string
	profile     string
	profileEtag string
	name        string
}

func (w *world) parcel(t *testing.T) parcel {
	t.Helper()
	p := parcel{merchant: w.merchant(t), name: "運送" + nonce()}
	option, err := w.sellerApp().CreateMyShippingOption(context.Background(), as(p.merchant, &pb.CreateMyShippingOptionRequest{Option: &pb.ShippingOption{Name: p.name}}))
	saved := ok(t, option, err).GetOption()
	p.option, p.optionEtag = saved.GetOptionId(), saved.GetEtag()
	profile, err := w.sellerApp().CreateMyShippingProfile(context.Background(), as(p.merchant, &pb.CreateMyShippingProfileRequest{Profile: shippingProfile(p.name, p.option)}))
	made := ok(t, profile, err).GetProfile()
	p.profile, p.profileEtag = made.GetProfileId(), made.GetEtag()
	return p
}

func shippingProfile(name, option string) *pb.ShippingProfile {
	return &pb.ShippingProfile{
		Name: name, HandlingDays: 3,
		Zones: []*pb.ShippingZone{{
			Name:    "台灣",
			Members: []*pb.ShippingZoneMember{{RegionCode: "TW"}},
			Rates: []*pb.ShippingRate{{
				OptionId: option, Kind: pb.ShippingRateKind_SHIPPING_RATE_KIND_FLAT, Amount: &moneypb.Money{CurrencyCode: "TWD", Units: 60},
				TransitDaysMin: 1, TransitDaysMax: 3,
			}},
		}},
	}
}

func (w *world) shippingOf(a actor) func(*testing.T) string {
	profiles := "(SELECT profile_id FROM shipping.shipping_profiles WHERE store_id = $1)"
	return w.snapshot(
		from("shipping.store_shipping_options WHERE store_id = $1", a.store),
		from("shipping.shipping_profiles WHERE store_id = $1", a.store),
		from("shipping.shipping_zones WHERE profile_id IN "+profiles, a.store),
		from("shipping.shipping_rates WHERE zone_id IN (SELECT zone_id FROM shipping.shipping_zones WHERE profile_id IN "+profiles+")", a.store),
	)
}

func parcelCase(of func(parcel) string, call func(w *world, who parcel, id string, target parcel) (proto.Message, error)) caseSetup {
	return func(t *testing.T, w *world) probe {
		a, b := w.parcel(t), w.parcel(t)
		return probe{
			target: of(a), absent: missingNumber,
			as: func(_ *testing.T, sent string) (proto.Message, error) { return call(w, b, sent, a) },
			owner: func(t *testing.T) {
				_, err := call(w, a, of(a), a)
				ownerOK(t, err)
			},
			snapshot: w.shippingOf(a.merchant),
			secrets:  []string{a.name},
		}
	}
}

func sellerShippingCases() map[string]caseSetup {
	ctx := context.Background()
	optionID := func(p parcel) string { return p.option }
	profileID := func(p parcel) string { return p.profile }
	update := func(w *world, who parcel, profile, etag, option string) (proto.Message, error) {
		msg := shippingProfile("改"+nonce(), option)
		msg.ProfileId, msg.Etag = profile, etag
		return reply(w.sellerApp().UpdateMyShippingProfile(ctx, as(who.merchant, &pb.UpdateMyShippingProfileRequest{Profile: msg})))
	}
	return map[string]caseSetup{
		key(sellerApp, "GetMyShippingProfile", "profile_id"): parcelCase(profileID, func(w *world, who parcel, id string, _ parcel) (proto.Message, error) {
			return reply(w.sellerApp().GetMyShippingProfile(ctx, as(who.merchant, &pb.GetMyShippingProfileRequest{ProfileId: id})))
		}),
		key(sellerApp, "DeleteMyShippingProfile", "profile_id"): parcelCase(profileID, func(w *world, who parcel, id string, target parcel) (proto.Message, error) {
			return reply(w.sellerApp().DeleteMyShippingProfile(ctx, as(who.merchant, &pb.DeleteMyShippingProfileRequest{ProfileId: id, Etag: target.profileEtag})))
		}),
		key(sellerApp, "UpdateMyShippingProfile", "profile.profile_id"): parcelCase(profileID, func(w *world, who parcel, id string, _ parcel) (proto.Message, error) {
			return update(w, who, id, who.profileEtag, who.option)
		}),
		key(sellerApp, "UpdateMyShippingProfile", "profile.zones.rates.option_id"): parcelCase(optionID, func(w *world, who parcel, id string, _ parcel) (proto.Message, error) {
			return update(w, who, who.profile, who.profileEtag, id)
		}),
		key(sellerApp, "CreateMyShippingProfile", "profile.zones.rates.option_id"): parcelCase(optionID, func(w *world, who parcel, id string, _ parcel) (proto.Message, error) {
			return reply(w.sellerApp().CreateMyShippingProfile(ctx, as(who.merchant, &pb.CreateMyShippingProfileRequest{Profile: shippingProfile("新"+nonce(), id)})))
		}),
		key(sellerApp, "DeleteMyShippingOption", "option_id"): func(t *testing.T, w *world) probe {
			a, b := w.parcel(t), w.parcel(t)
			spare, err := w.stack.Shipping.CreateShippingOption(ctx, shipping.ShippingOptionInput{StoreID: a.merchant.store, Name: "備用" + nonce()})
			spare = must(t, spare, err)
			etag := ""
			listed, err := w.sellerApp().ListMyShippingOptions(ctx, as(a.merchant, &pb.ListMyShippingOptionsRequest{}))
			for _, o := range ok(t, listed, err).GetOptions() {
				if o.GetOptionId() == fmt.Sprint(spare.ID) {
					etag = o.GetEtag()
				}
			}
			del := func(who actor, id string) (proto.Message, error) {
				return reply(w.sellerApp().DeleteMyShippingOption(ctx, as(who, &pb.DeleteMyShippingOptionRequest{OptionId: id, Etag: etag})))
			}
			target := fmt.Sprint(spare.ID)
			return probe{
				target: target, absent: missingNumber,
				as: func(_ *testing.T, sent string) (proto.Message, error) { return del(b.merchant, sent) },
				owner: func(t *testing.T) {
					_, err := del(a.merchant, target)
					ownerOK(t, err)
				},
				snapshot: w.shippingOf(a.merchant),
				secrets:  []string{a.name},
			}
		},
		key(sellerApp, "UpdateMyShippingOption", "option.option_id"): parcelCase(optionID, func(w *world, who parcel, id string, target parcel) (proto.Message, error) {
			return reply(w.sellerApp().UpdateMyShippingOption(ctx, as(who.merchant, &pb.UpdateMyShippingOptionRequest{
				Option: &pb.ShippingOption{OptionId: id, Etag: target.optionEtag, Name: "改" + nonce()},
			})))
		}),
	}
}
