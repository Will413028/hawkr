package seller

import (
	"context"
	"fmt"
	"math"

	"connectrpc.com/connect"
	moneypb "google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/shipzone"
)

var shippingProfilePaths = rpc.FieldPaths{
	"Name": "profile.name", "IsDefault": "profile.is_default", "ExpectedVersion": "profile.etag",
	"Zones": "profile.zones", "Zones[]": "profile.zones[]",
	"Zones[].Name": "profile.zones[].name", "Zones[].IsRestOfWorld": "profile.zones[].is_rest_of_world",
	"Zones[].HandlingDays": "profile.zones[].handling_days", "Zones[].TransitDays": "profile.zones[].transit_days_min",
	"Zones[].Members": "profile.zones[].members", "Zones[].Members[]": "profile.zones[].members[]",
	"Zones[].Rate.Kind": "profile.zones[].rate.kind", "Zones[].Rate.Currency": "profile.zones[].rate.amount",
	"Zones[].Rate.Amount": "profile.zones[].rate.amount", "Zones[].Rate.AdditionalItemAmount": "profile.zones[].rate.additional_item_amount",
	"Zones[].Rate.FreeShippingThreshold": "profile.zones[].rate.free_shipping_threshold",
}

func toShippingMember(m shipzone.Member) *pb.ShippingZoneMember {
	return &pb.ShippingZoneMember{RegionCode: m.RegionCode, AdministrativeArea: m.AdministrativeArea, Locality: m.Locality}
}

func toShippingProfile(p model.ShippingProfile, products int64) (*pb.ShippingProfile, error) {
	out := &pb.ShippingProfile{
		ProfileId: rpc.FormatID(p.ID), Name: p.Name, IsDefault: p.IsDefault, Etag: rpc.Etag(p.Version),
		ProductCount: int32(min(products, math.MaxInt32)), CreateTime: timestamppb.New(p.CreatedAt), UpdateTime: timestamppb.New(p.UpdatedAt), //nolint:gosec // 已限制在 int32 範圍內
	}
	for _, z := range p.Zones {
		amounts := rpc.NewAmounts(z.Rate.Currency)
		zone := &pb.ShippingZone{
			Name: z.Name, IsRestOfWorld: z.IsRestOfWorld, HandlingDays: z.HandlingDays,
			TransitDaysMin: z.TransitDaysMin, TransitDaysMax: z.TransitDaysMax,
			Rate: &pb.ShippingRate{
				Kind: rpc.EnumToProto[pb.ShippingRateKind](z.Rate.Kind), Amount: amounts.Of(z.Rate.Amount),
				FreeShippingThreshold: amounts.Opt(z.Rate.FreeShippingThreshold),
			},
		}
		if z.Rate.Kind == shipzone.RatePerItem {
			zone.Rate.AdditionalItemAmount = amounts.Of(z.Rate.AdditionalItemAmount)
		}
		if err := amounts.Err(); err != nil {
			return nil, err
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
	profiles, err := h.m.ShippingProfiles(ctx, current.StoreID)
	if err != nil {
		return nil, err
	}
	usage, err := h.m.ShippingProfileUsage(ctx, current.StoreID)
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
	id, err := rpc.ParseID("profile_id", req.Msg.GetProfileId())
	if err != nil {
		return nil, err
	}
	p, err := h.m.ShippingProfile(ctx, current.StoreID, id)
	if err != nil {
		return nil, err
	}
	usage, err := h.m.ShippingProfileUsage(ctx, current.StoreID)
	if err != nil {
		return nil, err
	}
	msg, err := toShippingProfile(p, usage[p.ID])
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.GetMyShippingProfileResponse{Profile: msg}), nil
}

func parseShippingZone(i int, z *pb.ShippingZone) (shipzone.Zone, error) {
	at := func(field string) string { return fmt.Sprintf("profile.zones[%d].%s", i, field) }
	rate := z.GetRate()
	if rate == nil {
		return shipzone.Zone{}, rpc.RequiredField(at("rate"), at("rate")+" 必填")
	}
	currency, amount, err := rpc.ParseMoney(at("rate.amount"), rate.GetAmount())
	if err != nil {
		return shipzone.Zone{}, err
	}
	out := shipzone.Zone{
		Name: z.GetName(), IsRestOfWorld: z.GetIsRestOfWorld(), HandlingDays: z.GetHandlingDays(),
		TransitDaysMin: z.GetTransitDaysMin(), TransitDaysMax: z.GetTransitDaysMax(),
		Rate: shipzone.Rate{
			Kind: rpc.EnumFromProto[shipzone.RateKind](rate.GetKind()), Currency: currency, Amount: amount,
		},
	}
	for _, c := range []struct {
		path string
		in   *moneypb.Money
		set  func(int64)
		opt  func(*int64)
	}{
		{"rate.additional_item_amount", rate.GetAdditionalItemAmount(), func(v int64) { out.Rate.AdditionalItemAmount = v }, nil},
		{"rate.free_shipping_threshold", rate.GetFreeShippingThreshold(), nil, func(v *int64) { out.Rate.FreeShippingThreshold = v }},
	} {
		if c.in == nil {
			continue
		}
		cur, v, err := rpc.ParseMoney(at(c.path), c.in)
		if err != nil {
			return shipzone.Zone{}, err
		}
		if cur != currency {
			return shipzone.Zone{}, rpc.MoneyFieldError(at(c.path), at(c.path)+" 的幣別必須與 rate.amount 相同")
		}
		if c.set != nil {
			c.set(v)
		} else {
			c.opt(&v)
		}
	}
	for _, m := range z.GetMembers() {
		out.Members = append(out.Members, shipzone.Member{
			RegionCode: m.GetRegionCode(), AdministrativeArea: m.GetAdministrativeArea(), Locality: m.GetLocality(),
		})
	}
	return out, nil
}

func parseShippingProfileInput(storeID int64, msg *pb.ShippingProfile) (model.ShippingProfileInput, error) {
	in := model.ShippingProfileInput{StoreID: storeID, Name: msg.GetName(), IsDefault: msg.GetIsDefault()}
	for i, z := range msg.GetZones() {
		zone, err := parseShippingZone(i, z)
		if err != nil {
			return model.ShippingProfileInput{}, err
		}
		in.Zones = append(in.Zones, zone)
	}
	return in, nil
}

func (h *App) shippingProfileResponse(ctx context.Context, storeID int64, saved model.ShippingProfile) (*pb.ShippingProfile, error) {
	usage, err := h.m.ShippingProfileUsage(ctx, storeID)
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
		return nil, rpc.RequiredField("profile", "profile 必填")
	}
	in, err := parseShippingProfileInput(current.StoreID, msg)
	if err != nil {
		return nil, err
	}
	saved, err := h.m.CreateShippingProfile(ctx, in)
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
		return nil, rpc.RequiredField("profile", "profile 必填")
	}
	profileID, err := rpc.ParseID("profile.profile_id", msg.GetProfileId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(msg.GetEtag(), "profile.etag")
	if err != nil {
		return nil, err
	}
	in, err := parseShippingProfileInput(current.StoreID, msg)
	if err != nil {
		return nil, err
	}
	in.ProfileID, in.ExpectedVersion = profileID, version
	saved, err := h.m.UpdateShippingProfile(ctx, in)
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
	id, err := rpc.ParseID("profile_id", req.Msg.GetProfileId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.VersionFromEtag(req.Msg.GetEtag())
	if err != nil {
		return nil, err
	}
	if err := h.m.DeleteShippingProfile(ctx, current.StoreID, id, version); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.DeleteMyShippingProfileResponse{}), nil
}

func (h *App) ListShippingZoneTemplates(_ context.Context, _ *connect.Request[pb.ListShippingZoneTemplatesRequest]) (*connect.Response[pb.ListShippingZoneTemplatesResponse], error) {
	out := &pb.ListShippingZoneTemplatesResponse{Templates: []*pb.ShippingZoneTemplate{}}
	for _, t := range model.ShippingTemplates() {
		tpl := &pb.ShippingZoneTemplate{Key: t.Key}
		for _, m := range t.Members {
			tpl.Members = append(tpl.Members, toShippingMember(m))
		}
		out.Templates = append(out.Templates, tpl)
	}
	return connect.NewResponse(out), nil
}
