package seller

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/Will413028/hawkr/backend/internal/httpapi/blocks"
	httpdelegation "github.com/Will413028/hawkr/backend/internal/httpapi/delegation"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1/sellerv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/measurepb"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/postal"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	modshipping "github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type ProfileProductCounts interface {
	ShippingProfileUsage(ctx context.Context, storeID ids.StoreID) (map[ids.ShippingProfileID]int64, error)
}

type Module interface {
	LookupBusinessRegistration(ctx context.Context, taxID string) (model.Registration, bool, error)
	Apply(context.Context, model.ApplyInput) (model.Store, error)
	StoreOpening(ctx context.Context, accountID ids.AccountID) (model.StoreOpening, error)
	Store(ctx context.Context, storeID ids.StoreID) (model.Store, error)
	AccountStores(ctx context.Context, accountID ids.AccountID) ([]model.Store, error)
	UpdateProfile(context.Context, model.UpdateProfileInput, *delegatedactor.Actor) (model.Store, error)
	CompleteOnboarding(ctx context.Context, storeID ids.StoreID, expectedVersion int64) (model.Store, error)
	CloseCurrent(context.Context, ids.AccountID) (model.Store, error)
	CancelClosing(context.Context, ids.AccountID) (model.Store, error)
	SaveKYCDraft(context.Context, model.KYCDraftInput) (model.KYCApplication, error)
	MyKYC(ctx context.Context, accountID ids.AccountID) (model.KYCApplication, error)
	SubmitKYC(context.Context, model.SubmitKYCInput) (model.KYCApplication, error)
	CancelKYC(context.Context, model.CancelKYCInput) (model.KYCApplication, error)
	blockModule
}

type Sanctions interface {
	AccountMeasures(context.Context, moderation.AccountMeasureListInput) (moderation.MeasurePage, error)
	AccountMeasure(ctx context.Context, accountID ids.AccountID, measureID ids.MeasureID) (moderation.Measure, error)
	SubmitAppeal(context.Context, moderation.SubmitAppealInput) (moderation.Measure, error)
	RequestRemediation(context.Context, moderation.RequestRemediationInput) (moderation.Measure, error)
	AccountInquiries(context.Context, moderation.AccountInquiryListInput) (moderation.SellerInquiryPage, error)
	AccountInquiry(ctx context.Context, accountID ids.AccountID, inquiryID ids.CaseInquiryID) (moderation.SellerInquiry, error)
	ReplyToInquiry(context.Context, moderation.ReplyToInquiryInput) (moderation.SellerInquiry, error)
}

type Shipping interface {
	ShippingProfiles(ctx context.Context, storeID ids.StoreID) ([]modshipping.ShippingProfile, error)
	ShippingProfile(ctx context.Context, storeID ids.StoreID, profileID ids.ShippingProfileID) (modshipping.ShippingProfile, error)
	ShippingFeeConfigured(ctx context.Context, storeID ids.StoreID) (bool, error)
	CreateShippingProfile(context.Context, modshipping.ShippingProfileInput) (modshipping.ShippingProfile, error)
	UpdateShippingProfile(context.Context, modshipping.ShippingProfileInput) (modshipping.ShippingProfile, error)
	DeleteShippingProfile(ctx context.Context, storeID ids.StoreID, profileID ids.ShippingProfileID, expectedVersion int64) error
	ShippingOptions(ctx context.Context, storeID ids.StoreID) ([]modshipping.ShippingOption, error)
	CreateShippingOption(context.Context, modshipping.ShippingOptionInput) (modshipping.ShippingOption, error)
	UpdateShippingOption(context.Context, modshipping.ShippingOptionInput) (modshipping.ShippingOption, error)
	DeleteShippingOption(ctx context.Context, storeID ids.StoreID, optionID ids.ShippingOptionID, expectedVersion int64) error
}

type Followers interface {
	Subscribers(context.Context, buyer.SubscribersInput) (buyer.SubscriberPage, error)
	BatchDisplay(context.Context, []ids.BuyerID) ([]buyer.Display, error)
}

type ClosingOrders interface {
	CountUnsettledOrders(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (int32, error)
}

type App struct {
	caller    rpc.Caller
	m         Module
	sanctions Sanctions
	shipping  Shipping
	counts    ProfileProductCounts
	payments  Payments
	orders    ClosingOrders
	followers Followers
	blocking  blocks.Sources
	images    rpc.Images
	dash      Dashboard
	stats     *StatsSource
	links     measurepb.ContentSource
	web       rpc.WebOrigin
	runner    httpdelegation.Runner
	idem      rpc.IdempotencyStore
	log       *slog.Logger
}

var _ sellerv1connect.SellerAppServiceHandler = (*App)(nil)

var ErrShippingRequired = errors.New("httpapi/seller：運送設定需要 shipping 模組")

var ErrDelegationRequired = errors.New("httpapi/seller：GetMyStore 接受代行 session，需要 delegation")

var ErrIdempotencyRequired = errors.New("httpapi/seller：UpdateMyStore 要防重送，需要 idempotency")

var ErrPaymentsRequired = errors.New("httpapi/seller：需要收款帳戶的來源（payment 模組）")

var ErrClosingOrdersRequired = errors.New("httpapi/seller：GetMyStore 需要未結訂單筆數的來源（ordering 模組）")

var ErrProfileProductCountsRequired = errors.New("httpapi/seller：運送設定需要商品數的來源（catalog 模組）")

var ErrBlockingRequired = errors.New("httpapi/seller：封鎖需要內容作者的來源與跨身分規則的身分來源")

var ErrLinksRequired = errors.New("httpapi/seller：需要內容快照連結目標是否還在的查詢來源（social 模組）")

func NewApp(m Module, caller rpc.Caller, sanctions Sanctions, shipping Shipping, counts ProfileProductCounts, payments Payments, orders ClosingOrders, followers Followers, images rpc.Images, dash Dashboard, stats *StatsSource, links measurepb.ContentSource, web rpc.WebOrigin, blocking blocks.Sources, runner httpdelegation.Runner, idem rpc.IdempotencyStore, log *slog.Logger) (*App, error) {
	if shipping == nil {
		return nil, ErrShippingRequired
	}
	if links == nil {
		return nil, ErrLinksRequired
	}
	if runner == nil {
		return nil, ErrDelegationRequired
	}
	if idem == nil {
		return nil, ErrIdempotencyRequired
	}
	if stats == nil {
		return nil, ErrStatsSourceRequired
	}
	if counts == nil {
		return nil, ErrProfileProductCountsRequired
	}
	if payments == nil {
		return nil, ErrPaymentsRequired
	}
	if orders == nil {
		return nil, ErrClosingOrdersRequired
	}
	if web.IsZero() {
		return nil, ErrWebOriginRequired
	}
	if !blocking.Complete() {
		return nil, ErrBlockingRequired
	}
	required.Deps("seller.NewApp", map[string]bool{"Logger": log == nil, "Dashboard.Log": dash.Log == nil})
	return &App{m: m, caller: caller, sanctions: sanctions, shipping: shipping, counts: counts, payments: payments, orders: orders, followers: followers, blocking: blocking, images: images, dash: dash, stats: stats, links: links, web: web, runner: runner, idem: idem, log: log}, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

var errNoPrincipal = errors.New("httpapi/seller：ctx 裡沒有呼叫者")

var (
	applyPaths = postal.Merge(rpc.FieldPaths{
		"StoreName": "store_name", "Description": "description", "ContactPhone": "contact_phone",
		"Prize": "prize", "AcceptedAgreements": "accepted_agreements",
	}, postal.Paths("address", "address"))
	updatePaths = postal.Merge(rpc.FieldPaths{
		"StoreName": "store.store_name", "Description": "store.description", "ContactPhone": "store.contact_phone",
		"ContactName": "store.contact_name", "ContactMobile": "store.contact_mobile", "SupportEmail": "store.support_email",
		"Prize":      "store.prize",
		"WebsiteURL": "store.website_url",
		"LogoToken":  "store.logo_staged_token", "CoverToken": "store.cover_staged_token",
	}, postal.Paths("address", "store.address"))
)

func acceptances(in []*pb.AgreementAcceptance) []model.AgreementAcceptance {
	out := make([]model.AgreementAcceptance, 0, len(in))
	for _, a := range in {
		out = append(out, model.AgreementAcceptance{Kind: rpc.EnumFromProto[model.AgreementKind](a.GetKind()), Version: a.GetVersion()})
	}
	return out
}

func (h *App) toStore(s model.Store) *pb.Store {
	out := &pb.Store{
		Id: s.StoreID.String(), StoreCode: strconv.FormatInt(s.StoreCode, 10), StoreName: s.StoreName,
		Description: deref(s.Description), ContactPhone: deref(s.ContactPhone),
		ContactName: deref(s.ContactName), ContactMobile: deref(s.ContactMobile), SupportEmail: deref(s.SupportEmail),
		Prize:               deref(s.Prize),
		WebsiteUrl:          deref(s.WebsiteURL),
		OnboardingCompleted: s.OnboardingCompleted,
		CurrencyCode:        s.Currency,
		Status:              rpc.EnumToProto[pb.StoreStatus](s.Status),
		CreateTime:          timestamppb.New(s.CreatedAt), UpdateTime: timestamppb.New(s.UpdatedAt), Etag: rpc.Etag(s.Version),
	}
	if s.Address != nil {
		out.Address = postal.ToProto(*s.Address)
	}
	if s.LogoKey != nil {
		out.Logo = h.images.Image(*s.LogoKey)
	}
	if s.CoverKey != nil {
		out.CoverImage = h.images.Image(*s.CoverKey)
	}
	return out
}

func (h *App) ApplyStore(ctx context.Context, req *connect.Request[pb.ApplyStoreRequest]) (*connect.Response[pb.ApplyStoreResponse], error) {
	p, err := h.caller.Account(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	var address *postaladdr.Address
	if addr := msg.GetAddress(); addr != nil {
		a := postal.FromProto(addr)
		address = &a
	}
	created, err := h.m.Apply(ctx, model.ApplyInput{
		AccountID: p.AccountID, StoreName: msg.GetStoreName(), Description: msg.GetDescription(), ContactPhone: msg.GetContactPhone(),
		Prize: msg.GetPrize(), Address: address,
		AcceptedAgreements: acceptances(msg.GetAcceptedAgreements()),
		ClientIP:           rpc.ClientIPFrom(ctx), UserAgent: req.Header().Get("User-Agent"),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, applyPaths)
	}
	return connect.NewResponse(&pb.ApplyStoreResponse{Store: h.toStore(created)}), nil
}

func (h *App) GetMyStoreOpening(ctx context.Context, _ *connect.Request[pb.GetMyStoreOpeningRequest]) (*connect.Response[pb.GetMyStoreOpeningResponse], error) {
	p, err := h.caller.Account(ctx)
	if err != nil {
		return nil, err
	}
	opening, err := h.m.StoreOpening(ctx, p.AccountID)
	if err != nil {
		return nil, err
	}
	out := &pb.GetMyStoreOpeningResponse{CanApplyStore: opening.CanApply}
	for _, u := range opening.Unavailable {
		out.Unavailabilities = append(out.Unavailabilities, &pb.StoreOpeningUnavailability{
			Reason: rpc.EnumToProto[pb.StoreOpeningUnavailableReason](u.Blocker), Message: rpc.LocalizedMessage(u.Message),
		})
	}
	return connect.NewResponse(out), nil
}

func (h *App) GetMyStore(ctx context.Context, _ *connect.Request[pb.GetMyStoreRequest]) (*connect.Response[pb.GetMyStoreResponse], error) {
	if c, err := httpdelegation.CallerFrom(ctx); err == nil {
		var out *pb.GetMyStoreResponse
		err := httpdelegation.Read(ctx, h.runner, c, c.Session.Target.StoreID.String(), func(ctx context.Context, st model.Store) error {
			response, err := h.storeResponse(ctx, st)
			out = response
			return err
		})
		if err != nil {
			return nil, err
		}
		forDelegate(out.GetStore())
		return connect.NewResponse(out), nil
	}
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.storeResponse(ctx, current)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) storeClosing(ctx context.Context, current model.Store) (*pb.StoreClosing, error) {
	if current.Status != model.Closing && current.Status != model.Closed {
		return nil, nil
	}
	count, err := h.orders.CountUnsettledOrders(ctx, ids.BuyerID{}, current.StoreID)
	if err != nil {
		return nil, err
	}
	owed, err := h.payments.HasUnsettledPayouts(ctx, current.StoreID)
	if err != nil {
		return nil, err
	}
	out := &pb.StoreClosing{
		UnsettledOrderCount: count,
		CanCancel:           model.WithdrawableByOwner(current.Status, current.ClosingReasons),
		HasUnsettledPayouts: owed,
	}
	for _, r := range current.ClosingReasons {
		kind := rpc.EnumToProto[pb.StoreClosingKind](r.Kind)
		if !slices.Contains(out.Reasons, kind) {
			out.Reasons = append(out.Reasons, kind)
		}
	}
	return out, nil
}

func (h *App) storeResponse(ctx context.Context, current model.Store) (*pb.GetMyStoreResponse, error) {
	closing, err := h.storeClosing(ctx, current)
	if err != nil {
		return nil, err
	}
	out := &pb.GetMyStoreResponse{Closing: closing, Store: h.toStore(current), Stats: h.stats.Store(ctx, current.StoreID), Suspended: current.Suspended()}
	statuses := model.CapabilitiesOf(current)
	out.Capabilities = make([]*pb.CapabilityStatus, 0, len(statuses))
	for _, st := range statuses {
		status := &pb.CapabilityStatus{Capability: capabilityPB(st.Capability), Active: st.Active}
		for _, r := range st.Missing {
			status.Missing = append(status.Missing, rpc.EnumToProto[pb.SellerRequirement](r))
		}
		out.Capabilities = append(out.Capabilities, status)
	}
	return out, nil
}

func (h *App) UpdateMyStore(ctx context.Context, req *connect.Request[pb.UpdateMyStoreRequest]) (*connect.Response[pb.UpdateMyStoreResponse], error) {
	requestID, err := httpdelegation.ParseRequestID(req.Msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	msg := req.Msg.GetStore()
	if msg == nil {
		return nil, rpc.DeveloperFieldError("store", "store is required")
	}
	v, err := rpc.RequiredVersionField(msg.GetEtag(), "store.etag")
	if err != nil {
		return nil, err
	}
	for _, t := range []struct{ path, token string }{
		{"logo_staged_token", msg.GetLogoStagedToken()}, {"cover_staged_token", msg.GetCoverStagedToken()},
	} {
		if t.token == "" && slices.Contains(req.Msg.GetUpdateMask().GetPaths(), t.path) {
			return nil, rpc.DeveloperFieldError("store."+t.path, t.path+" in update_mask needs a staged token; a logo or cover cannot be cleared")
		}
	}
	paths, err := rpc.WritableFields(msg, req.Msg.GetUpdateMask())
	if err != nil {
		return nil, err
	}
	in := model.UpdateProfileInput{ExpectedVersion: v}
	has := func(path string) bool { return slices.Contains(paths, path) }
	text := func(path string, dst **string, val string) {
		if has(path) {
			*dst = &val
		}
	}
	text("store_name", &in.StoreName, msg.GetStoreName())
	text("description", &in.Description, msg.GetDescription())
	text("contact_phone", &in.ContactPhone, msg.GetContactPhone())
	text("contact_name", &in.ContactName, msg.GetContactName())
	text("contact_mobile", &in.ContactMobile, msg.GetContactMobile())
	text("support_email", &in.SupportEmail, msg.GetSupportEmail())
	text("prize", &in.Prize, msg.GetPrize())
	text("website_url", &in.WebsiteURL, msg.GetWebsiteUrl())
	if has("address") {
		address := postal.FromProto(msg.GetAddress())
		in.Address = &address
	}
	if has("logo_staged_token") {
		in.LogoToken = msg.GetLogoStagedToken()
	}
	if has("cover_staged_token") {
		in.CoverToken = msg.GetCoverStagedToken()
	}
	var out *pb.UpdateMyStoreResponse
	if c, derr := httpdelegation.CallerFrom(ctx); derr == nil {
		out, err = h.delegatedUpdate(ctx, c, req.Msg, requestID, paths, in)
	} else {
		out, err = h.ownerUpdate(ctx, req.Msg, requestID, in)
	}
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) ownerUpdate(ctx context.Context, req *pb.UpdateMyStoreRequest, requestID uuid.UUID, in model.UpdateProfileInput) (*pb.UpdateMyStoreResponse, error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	hash, err := rpc.RequestHash(req)
	if err != nil {
		return nil, err
	}
	in.StoreID, in.UploaderID = current.StoreID, current.AccountID
	key := idempotency.Key{StoreID: current.StoreID, Method: sellerv1connect.SellerAppServiceUpdateMyStoreProcedure, RequestID: requestID}
	out, _, err := rpc.Idempotent(ctx, h.idem, key, hash, newUpdateMyStoreResponse, func(ctx context.Context) (*pb.UpdateMyStoreResponse, error) {
		return h.updateStore(ctx, in, nil)
	})
	return out, err
}

func (h *App) delegatedUpdate(ctx context.Context, c httpdelegation.Caller, req *pb.UpdateMyStoreRequest, requestID uuid.UUID, paths []string, in model.UpdateProfileInput) (*pb.UpdateMyStoreResponse, error) {
	in.StoreID = c.Session.Target.StoreID
	version := in.ExpectedVersion
	out, err := httpdelegation.IdempotentWrite(ctx, h.runner, h.idem, h.log, c,
		httpdelegation.Write[*pb.UpdateMyStoreResponse]{
			Procedure: sellerv1connect.SellerAppServiceUpdateMyStoreProcedure, Request: req, New: newUpdateMyStoreResponse,
			Audit: moddelegation.DelegatedWrite{
				RequestID: requestID, ResourceID: in.StoreID.String(), Version: &version,
			},
		},
		func(ctx context.Context, _ model.Store, actor *delegatedactor.Actor) (*pb.UpdateMyStoreResponse, error) {
			if slices.ContainsFunc(paths, ownerOnlyPath) {
				return nil, apperr.ForUser(apperr.KindPermissionDenied, text.SellerContactOwnerOnly(uitext.LocaleFrom(ctx)))
			}
			return h.updateStore(ctx, in, actor)
		})
	if err != nil {
		return nil, err
	}
	forDelegate(out.GetStore())
	return out, nil
}

func (h *App) updateStore(ctx context.Context, in model.UpdateProfileInput, actor *delegatedactor.Actor) (*pb.UpdateMyStoreResponse, error) {
	updated, err := h.m.UpdateProfile(ctx, in, actor)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, updatePaths)
	}
	return &pb.UpdateMyStoreResponse{Store: h.toStore(updated)}, nil
}

func newUpdateMyStoreResponse() *pb.UpdateMyStoreResponse { return &pb.UpdateMyStoreResponse{} }

func ownerOnlyPath(path string) bool {
	return path == "contact_name" || path == "contact_mobile" || path == "support_email"
}

func forDelegate(s *pb.Store) {
	s.ContactName, s.ContactMobile, s.SupportEmail = "", "", ""
}

func (h *App) CompleteMyStoreOnboarding(ctx context.Context, req *connect.Request[pb.CompleteMyStoreOnboardingRequest]) (*connect.Response[pb.CompleteMyStoreOnboardingResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	v, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	updated, err := h.m.CompleteOnboarding(ctx, current.StoreID, v)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.CompleteMyStoreOnboardingResponse{Store: h.toStore(updated)}), nil
}

func (h *App) ListMyFollowers(ctx context.Context, req *connect.Request[pb.ListMyFollowersRequest]) (*connect.Response[pb.ListMyFollowersResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	scope := rpc.PageScope(sellerv1connect.SellerAppServiceListMyFollowersProcedure, current.StoreID)
	after, err := rpc.ValidCursor[buyer.Cursor](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.followers.Subscribers(ctx, buyer.SubscribersInput{StoreID: current.StoreID, PageSize: req.Msg.GetPageSize(), After: after})
	if err != nil {
		return nil, err
	}
	buyerIDs := make([]ids.BuyerID, len(page.Items))
	for i, item := range page.Items {
		buyerIDs[i] = item.BuyerID
	}
	displays, err := h.followers.BatchDisplay(ctx, buyerIDs)
	if err != nil {
		return nil, err
	}
	displayOf := make(map[ids.BuyerID]buyer.Display, len(displays))
	for _, d := range displays {
		displayOf[d.BuyerID] = d
	}
	out := &pb.ListMyFollowersResponse{Followers: make([]*pb.Follower, len(page.Items))}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	for i, item := range page.Items {
		d, ok := displayOf[item.BuyerID]
		if !ok {
			return nil, apperr.DeveloperOnly(apperr.KindUnavailable, "buyer display data is incomplete")
		}
		card := &pb.BuyerCard{Id: item.BuyerID.String(), Deleted: d.Deleted}
		if !d.Deleted {
			card.DisplayName = deref(d.DisplayName)
			if d.Avatar != nil {
				if err := rpc.ObjectKey(*d.Avatar); err != nil {
					return nil, err
				}
				card.Avatar = h.images.Image(*d.Avatar)
			}
		}
		out.Followers[i] = &pb.Follower{Buyer: card, CreateTime: timestamppb.New(item.Time)}
	}
	return connect.NewResponse(out), nil
}

func (h *App) CloseMyStore(ctx context.Context, _ *connect.Request[pb.CloseMyStoreRequest]) (*connect.Response[pb.CloseMyStoreResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	closed, err := h.m.CloseCurrent(ctx, current.AccountID)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.CloseMyStoreResponse{Store: h.toStore(closed)}), nil
}

func (h *App) CancelMyStoreClosing(ctx context.Context, _ *connect.Request[pb.CancelMyStoreClosingRequest]) (*connect.Response[pb.CancelMyStoreClosingResponse], error) {
	current, err := storeFrom(ctx)
	if err != nil {
		return nil, err
	}
	resumed, err := h.m.CancelClosing(ctx, current.AccountID)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.CancelMyStoreClosingResponse{Store: h.toStore(resumed)}), nil
}

func capabilityPB(c model.Capability) pb.SellerCapability {
	return rpc.EnumToProto[pb.SellerCapability](strings.TrimPrefix(string(c), "CAP_"))
}
