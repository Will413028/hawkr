package seller

import (
	"context"
	"fmt"
	"math"

	"connectrpc.com/connect"
	moneypb "google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	modshipping "github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

var shippingProfilePaths = rpc.FieldPaths{
	"Name": "profile.name", "IsDefault": "profile.is_default", "ExpectedVersion": "profile.etag",
	"Zones": "profile.zones", "Zones[]": "profile.zones[]",
	"HandlingDays": "profile.handling_days",
	"Zones[].Name": "profile.zones[].name", "Zones[].IsRestOfWorld": "profile.zones[].is_rest_of_world",
	"Zones[].Members": "profile.zones[].members", "Zones[].Members[]": "profile.zones[].members[]",
	"Zones[].Rates": "profile.zones[].rates", "Zones[].Rates[]": "profile.zones[].rates[]",
	"Zones[].Rates[].OptionID": "profile.zones[].rates[].option_id", "Zones[].Rates[].Kind": "profile.zones[].rates[].kind",
	"Zones[].Rates[].Currency": "profile.zones[].rates[].amount", "Zones[].Rates[].Amount": "profile.zones[].rates[].amount",
	"Zones[].Rates[].AdditionalItemAmount":  "profile.zones[].rates[].additional_item_amount",
	"Zones[].Rates[].FreeShippingThreshold": "profile.zones[].rates[].free_shipping_threshold",
	"Zones[].Rates[].TransitDays":           "profile.zones[].rates[].transit_days_min",
}

var shippingOptionPaths = rpc.FieldPaths{
	"Name": "option.name", "ExpectedVersion": "option.etag",
}

func toShippingMember(m modshipping.Member) *pb.ShippingZoneMember {
	return &pb.ShippingZoneMember{RegionCode: m.RegionCode, AdministrativeArea: m.AdministrativeArea, Locality: m.Locality}
}

func toShippingProfile(p modshipping.ShippingProfile, products int64) (*pb.ShippingProfile, error) {
	out := &pb.ShippingProfile{
		ProfileId: p.ID.String(), Name: p.Name, IsDefault: p.IsDefault, HandlingDays: p.HandlingDays, Etag: rpc.Etag(p.Version),
		ProductCount: int32(min(products, math.MaxInt32)), CreateTime: timestamppb.New(p.CreatedAt), UpdateTime: timestamppb.New(p.UpdatedAt), //nolint:gosec // 已限制在 int32 範圍內
	}
	for _, z := range p.Zones {
		zone := &pb.ShippingZone{Name: z.Name, IsRestOfWorld: z.IsRestOfWorld}
		for _, r := range z.Rates {
			amounts := rpc.NewAmounts(r.Currency)
			rate := &pb.ShippingRate{
				OptionId: r.OptionID.String(), Kind: rpc.EnumToProto[pb.ShippingRateKind](r.Kind), Amount: amounts.Of(r.Amount),
				FreeShippingThreshold: amounts.Opt(r.FreeShippingThreshold), TransitDaysMin: r.TransitDaysMin, TransitDaysMax: r.TransitDaysMax,
			}
			if r.Kind == modshipping.RatePerItem {
				rate.AdditionalItemAmount = amounts.Of(r.AdditionalItemAmount)
			}
			if err := amounts.Err(); err != nil {
				return nil, err
			}
			zone.Rates = append(zone.Rates, rate)
		}
		for _, m := range z.Members {
			zone.Members = append(zone.Members, toShippingMember(m))
		}
		out.Zones = append(out.Zones, zone)
	}
	return out, nil
}

func (h *App) ListMyShippingProfiles(ctx context.Context, _ *connect.Request[pb.ListMyShippingProfilesRequest]) (*connect.Response[pb.ListMyShippingProfilesResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	profiles, err := h.shipping.ShippingProfiles(ctx, current.StoreID)
	if err != nil {
		return nil, err
	}
	usage, err := h.counts.ShippingProfileUsage(ctx, current.StoreID)
	if err != nil {
		return nil, err
	}
	out := &pb.ListMyShippingProfilesResponse{Profiles: []*pb.ShippingProfile{}}
	for _, p := range profiles {
		msg, err := toShippingProfile(p, usage[p.ID])
		if err != nil {
			return nil, err
		}
		out.Profiles = append(out.Profiles, msg)
	}
	return connect.NewResponse(out), nil
}

func (h *App) GetMyShippingProfile(ctx context.Context, req *connect.Request[pb.GetMyShippingProfileRequest]) (*connect.Response[pb.GetMyShippingProfileResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.ShippingProfileID]("profile_id", req.Msg.GetProfileId())
	if err != nil {
		return nil, err
	}
	p, err := h.shipping.ShippingProfile(ctx, current.StoreID, id)
	if err != nil {
		return nil, err
	}
	usage, err := h.counts.ShippingProfileUsage(ctx, current.StoreID)
	if err != nil {
		return nil, err
	}
	msg, err := toShippingProfile(p, usage[p.ID])
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetMyShippingProfileResponse{Profile: msg}), nil
}

func parseShippingRate(ctx context.Context, i, j int, rate *pb.ShippingRate) (modshipping.Rate, error) {
	at := func(field string) string { return fmt.Sprintf("profile.zones[%d].rates[%d].%s", i, j, field) }
	optionID, err := rpc.ParseEntityUUID[ids.ShippingOptionID](at("option_id"), rate.GetOptionId())
	if err != nil {
		return modshipping.Rate{}, err
	}
	currency, amount, err := rpc.ParseMoney(ctx, at("amount"), rate.GetAmount())
	if err != nil {
		return modshipping.Rate{}, err
	}
	out := modshipping.Rate{
		OptionID: optionID, Kind: rpc.EnumFromProto[modshipping.RateKind](rate.GetKind()), Currency: currency, Amount: amount,
		TransitDaysMin: rate.GetTransitDaysMin(), TransitDaysMax: rate.GetTransitDaysMax(),
	}
	for _, c := range []struct {
		path string
		in   *moneypb.Money
		set  func(int64)
		opt  func(*int64)
	}{
		{"additional_item_amount", rate.GetAdditionalItemAmount(), func(v int64) { out.AdditionalItemAmount = v }, nil},
		{"free_shipping_threshold", rate.GetFreeShippingThreshold(), nil, func(v *int64) { out.FreeShippingThreshold = v }},
	} {
		if c.in == nil {
			continue
		}
		cur, v, err := rpc.ParseMoney(ctx, at(c.path), c.in)
		if err != nil {
			return modshipping.Rate{}, err
		}
		if cur != currency {
			return modshipping.Rate{}, rpc.DeveloperFieldError(at(c.path), at(c.path)+" must use the same currency as amount")
		}
		if c.set != nil {
			c.set(v)
		} else {
			c.opt(&v)
		}
	}
	return out, nil
}

func parseShippingZone(ctx context.Context, i int, z *pb.ShippingZone) (modshipping.Zone, error) {
	out := modshipping.Zone{Name: z.GetName(), IsRestOfWorld: z.GetIsRestOfWorld()}
	for j, r := range z.GetRates() {
		rate, err := parseShippingRate(ctx, i, j, r)
		if err != nil {
			return modshipping.Zone{}, err
		}
		out.Rates = append(out.Rates, rate)
	}
	for _, m := range z.GetMembers() {
		out.Members = append(out.Members, modshipping.Member{
			RegionCode: m.GetRegionCode(), AdministrativeArea: m.GetAdministrativeArea(), Locality: m.GetLocality(),
		})
	}
	return out, nil
}

func parseShippingProfileInput(ctx context.Context, storeID ids.StoreID, msg *pb.ShippingProfile) (modshipping.ShippingProfileInput, error) {
	in := modshipping.ShippingProfileInput{StoreID: storeID, Name: msg.GetName(), IsDefault: msg.GetIsDefault(), HandlingDays: msg.GetHandlingDays()}
	for i, z := range msg.GetZones() {
		zone, err := parseShippingZone(ctx, i, z)
		if err != nil {
			return modshipping.ShippingProfileInput{}, err
		}
		in.Zones = append(in.Zones, zone)
	}
	return in, nil
}

func (h *App) shippingProfileResponse(ctx context.Context, storeID ids.StoreID, saved modshipping.ShippingProfile) (*pb.ShippingProfile, error) {
	usage, err := h.counts.ShippingProfileUsage(ctx, storeID)
	if err != nil {
		return nil, err
	}
	return toShippingProfile(saved, usage[saved.ID])
}

func (h *App) CreateMyShippingProfile(ctx context.Context, req *connect.Request[pb.CreateMyShippingProfileRequest]) (*connect.Response[pb.CreateMyShippingProfileResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg.GetProfile()
	if msg == nil {
		return nil, rpc.DeveloperFieldError("profile", "profile is required")
	}
	in, err := parseShippingProfileInput(ctx, current.StoreID, msg)
	if err != nil {
		return nil, err
	}
	saved, err := h.shipping.CreateShippingProfile(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, shippingProfilePaths)
	}
	out, err := h.shippingProfileResponse(ctx, current.StoreID, saved)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.CreateMyShippingProfileResponse{Profile: out}), nil
}

func (h *App) UpdateMyShippingProfile(ctx context.Context, req *connect.Request[pb.UpdateMyShippingProfileRequest]) (*connect.Response[pb.UpdateMyShippingProfileResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg.GetProfile()
	if msg == nil {
		return nil, rpc.DeveloperFieldError("profile", "profile is required")
	}
	profileID, err := rpc.ParseEntityUUID[ids.ShippingProfileID]("profile.profile_id", msg.GetProfileId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(msg.GetEtag(), "profile.etag")
	if err != nil {
		return nil, err
	}
	in, err := parseShippingProfileInput(ctx, current.StoreID, msg)
	if err != nil {
		return nil, err
	}
	in.ProfileID, in.ExpectedVersion = profileID, version
	saved, err := h.shipping.UpdateShippingProfile(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, shippingProfilePaths)
	}
	out, err := h.shippingProfileResponse(ctx, current.StoreID, saved)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.UpdateMyShippingProfileResponse{Profile: out}), nil
}

func (h *App) DeleteMyShippingProfile(ctx context.Context, req *connect.Request[pb.DeleteMyShippingProfileRequest]) (*connect.Response[pb.DeleteMyShippingProfileResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.ShippingProfileID]("profile_id", req.Msg.GetProfileId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.VersionFromEtag(req.Msg.GetEtag())
	if err != nil {
		return nil, err
	}
	if err := h.shipping.DeleteShippingProfile(ctx, current.StoreID, id, version); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.DeleteMyShippingProfileResponse{}), nil
}

func (h *App) ListShippingZoneTemplates(_ context.Context, _ *connect.Request[pb.ListShippingZoneTemplatesRequest]) (*connect.Response[pb.ListShippingZoneTemplatesResponse], error) {
	out := &pb.ListShippingZoneTemplatesResponse{Templates: []*pb.ShippingZoneTemplate{}, EnabledRegionCodes: postaladdr.EnabledRegions()}
	for _, t := range modshipping.ShippingTemplates() {
		tpl := &pb.ShippingZoneTemplate{Key: t.Key}
		for _, m := range t.Members {
			tpl.Members = append(tpl.Members, toShippingMember(m))
		}
		out.Templates = append(out.Templates, tpl)
	}
	return connect.NewResponse(out), nil
}

func toShippingOption(o modshipping.ShippingOption) *pb.ShippingOption {
	return &pb.ShippingOption{OptionId: o.ID.String(), Name: o.Name, Etag: rpc.Etag(o.Version), ZoneCount: o.ZoneCount}
}

func (h *App) ListMyShippingOptions(ctx context.Context, _ *connect.Request[pb.ListMyShippingOptionsRequest]) (*connect.Response[pb.ListMyShippingOptionsResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	options, err := h.shipping.ShippingOptions(ctx, current.StoreID)
	if err != nil {
		return nil, err
	}
	out := &pb.ListMyShippingOptionsResponse{Options: make([]*pb.ShippingOption, len(options))}
	for i, o := range options {
		out.Options[i] = toShippingOption(o)
	}
	return connect.NewResponse(out), nil
}

func (h *App) CreateMyShippingOption(ctx context.Context, req *connect.Request[pb.CreateMyShippingOptionRequest]) (*connect.Response[pb.CreateMyShippingOptionResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg.GetOption()
	if msg == nil {
		return nil, rpc.DeveloperFieldError("option", "option is required")
	}
	saved, err := h.shipping.CreateShippingOption(ctx, modshipping.ShippingOptionInput{StoreID: current.StoreID, Name: msg.GetName()})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, shippingOptionPaths)
	}
	return connect.NewResponse(&pb.CreateMyShippingOptionResponse{Option: toShippingOption(saved)}), nil
}

func (h *App) UpdateMyShippingOption(ctx context.Context, req *connect.Request[pb.UpdateMyShippingOptionRequest]) (*connect.Response[pb.UpdateMyShippingOptionResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg.GetOption()
	if msg == nil {
		return nil, rpc.DeveloperFieldError("option", "option is required")
	}
	optionID, err := rpc.ParseEntityUUID[ids.ShippingOptionID]("option.option_id", msg.GetOptionId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(msg.GetEtag(), "option.etag")
	if err != nil {
		return nil, err
	}
	saved, err := h.shipping.UpdateShippingOption(ctx, modshipping.ShippingOptionInput{StoreID: current.StoreID, OptionID: optionID, ExpectedVersion: version, Name: msg.GetName()})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, shippingOptionPaths)
	}
	return connect.NewResponse(&pb.UpdateMyShippingOptionResponse{Option: toShippingOption(saved)}), nil
}

func (h *App) DeleteMyShippingOption(ctx context.Context, req *connect.Request[pb.DeleteMyShippingOptionRequest]) (*connect.Response[pb.DeleteMyShippingOptionResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.ShippingOptionID]("option_id", req.Msg.GetOptionId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.VersionFromEtag(req.Msg.GetEtag())
	if err != nil {
		return nil, err
	}
	if err := h.shipping.DeleteShippingOption(ctx, current.StoreID, id, version); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.DeleteMyShippingOptionResponse{}), nil
}
