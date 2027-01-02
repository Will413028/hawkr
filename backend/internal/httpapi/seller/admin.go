package seller

import (
	"context"
	"log/slog"
	"strconv"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1/sellerv1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/measurepb"
	"github.com/Will413028/hawkr/backend/internal/httpapi/postal"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/redact"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/reveal"
)

type AdminModule interface {
	Store(ctx context.Context, storeID ids.StoreID) (model.Store, error)
	StoresByIDs(ctx context.Context, storeIDs []ids.StoreID) ([]model.Store, error)
	AdminStores(context.Context, model.StoreListInput) (model.StorePage, error)
	AdminStoreStats(context.Context) (model.StoreStats, error)
	StoreKYC(ctx context.Context, storeID ids.StoreID) (model.KYCApplication, bool, error)
	AdminKYCApplications(context.Context, model.KYCListInput) (model.KYCPage, error)
	AdminKYCApplication(ctx context.Context, applicationID uuid.UUID) (model.KYCAdminApplication, error)
	ListKYCDocumentAccesses(context.Context, model.KYCAuditListInput) (model.KYCDocumentAccessPage, error)
	ApproveKYC(context.Context, model.ApproveKYCInput) (model.KYCAdminApplication, error)
	RejectKYC(context.Context, model.RejectKYCInput) (model.KYCAdminApplication, error)
	RequeryKYCRegistration(context.Context, model.RequeryKYCRegistrationInput) (model.RegistrationCheck, error)
	AdminRevealContact(ctx context.Context, actor adminaudit.Actor, storeID ids.StoreID, grounds reveal.ContactGrounds) (model.Store, error)
}

type ShippingFees interface {
	ShippingFeeConfigured(ctx context.Context, storeID ids.StoreID) (bool, error)
}

type AdminSanctions interface {
	StoreWithActiveMeasures(ctx context.Context, storeID ids.StoreID) (moderation.StoreMeasures, error)
}

type Admin struct {
	sanctions AdminSanctions
	m         AdminModule
	shipping  ShippingFees
	images    rpc.Images
	payments  PaymentReader
	links     measurepb.ContentSource
	log       *slog.Logger
}

var _ sellerv1connect.SellerAdminServiceHandler = (*Admin)(nil)

func NewAdmin(m AdminModule, sanctions AdminSanctions, shipping ShippingFees, images rpc.Images, payments PaymentReader, links measurepb.ContentSource, log *slog.Logger) *Admin {
	required.Deps("seller.NewAdmin", map[string]bool{"Logger": log == nil})
	return &Admin{m: m, sanctions: sanctions, shipping: shipping, images: images, payments: payments, links: links, log: log}
}

var (
	listStoresPaths = rpc.FieldPaths{"Statuses": "status", "KYCStatus": "kyc_status"}
)

func (h *Admin) toStore(s model.Store) (*adminpb.Store, error) { return toAdminStore(h.images, s) }

func toAdminStore(images rpc.Images, s model.Store) (*adminpb.Store, error) {
	out := &adminpb.Store{
		Id: s.StoreID.String(), StoreCode: strconv.FormatInt(s.StoreCode, 10), AccountId: s.AccountID.String(),
		StoreName: s.StoreName, Description: deref(s.Description), ContactPhone: redact.Phone(deref(s.ContactPhone)),
		ContactName: redact.Name(deref(s.ContactName)), ContactMobile: redact.Phone(deref(s.ContactMobile)),
		SupportEmail: deref(s.SupportEmail),
		Prize:        deref(s.Prize), WebsiteUrl: deref(s.WebsiteURL),
		OnboardingCompleted: s.OnboardingCompleted,
		Status:              rpc.EnumToProto[pb.StoreStatus](s.Status),
		CreateTime:          timestamppb.New(s.CreatedAt), UpdateTime: timestamppb.New(s.UpdatedAt),
	}
	if s.Address != nil {
		out.Address = postal.ToProto(redact.Address(*s.Address))
	}
	if s.Closure != nil {
		out.CloseTime = timestamppb.New(s.Closure.ClosedAt)
	}
	for _, r := range s.ClosingReasons {
		reason := &adminpb.StoreClosingReason{Closer: rpc.EnumToProto[adminpb.StoreCloser](r.Kind)}
		if r.Kind == model.ClosedByTermination {
			reason.MeasureId = r.SourceID.String()
		}
		out.ClosingReasons = append(out.ClosingReasons, reason)
	}
	for _, image := range []struct {
		key *string
		dst **commonpb.Image
	}{{s.LogoKey, &out.Logo}, {s.CoverKey, &out.CoverImage}} {
		if image.key == nil {
			continue
		}
		if err := rpc.ObjectKey(*image.key); err != nil {
			return nil, err
		}
		*image.dst = images.Image(*image.key)
	}
	return out, nil
}

func suspendedScope(v *bool) string {
	switch {
	case v == nil:
		return "-"
	case *v:
		return "true"
	}
	return "false"
}

func (h *Admin) ListStores(ctx context.Context, req *connect.Request[adminpb.ListStoresRequest]) (*connect.Response[adminpb.ListStoresResponse], error) {
	msg := req.Msg
	in := model.StoreListInput{Query: msg.GetQuery(), PageSize: msg.GetPageSize(), KYCAwaitingReview: msg.GetKycAwaitingReview()}
	if msg.GetAccountId() != "" {
		accountID, err := rpc.ParseEntityID[ids.AccountID]("account_id", msg.GetAccountId())
		if err != nil {
			return nil, err
		}
		in.AccountID = &accountID
	}
	if msg.Suspended != nil {
		suspended := msg.GetSuspended()
		in.Suspended = &suspended
	}
	if status := rpc.EnumFromProto[model.Status](msg.GetStatus()); status != "" {
		in.Statuses = []model.Status{status}
	}
	if kyc := rpc.EnumFromProto[model.KYCStatus](msg.GetKycStatus()); kyc != "" {
		in.KYCStatus = &kyc
	}
	scope := rpc.FilterScope(sellerv1connect.SellerAdminServiceListStoresProcedure, in.Query, string(rpc.EnumFromProto[model.Status](msg.GetStatus())), msg.GetKycStatus().String(), msg.GetAccountId(), suspendedScope(msg.Suspended), strconv.FormatBool(msg.GetKycAwaitingReview()))
	after, err := rpc.ValidCursor[model.StoreCursor](scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	in.After = after
	page, err := h.m.AdminStores(ctx, in)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, listStoresPaths)
	}
	out := &adminpb.ListStoresResponse{Stores: make([]*adminpb.StoreListItem, len(page.Items))}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	for i, item := range page.Items {
		store, err := h.toStore(item.Store)
		if err != nil {
			return nil, err
		}
		out.Stores[i] = &adminpb.StoreListItem{
			Store: store, Suspended: item.Store.Suspended(),
			DelegationUnavailabilities: toStoreActionUnavailabilities(item.Store.ActionUnavailableReasons(model.StoreActionDelegate), model.StoreActionDelegate),
		}
		if item.KYCStatus != nil {
			status := rpc.EnumToProto[pb.KYCStatus](*item.KYCStatus)
			out.Stores[i].KycStatus = &status
		}
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) GetStoreStats(ctx context.Context, _ *connect.Request[adminpb.GetStoreStatsRequest]) (*connect.Response[adminpb.GetStoreStatsResponse], error) {
	stats, err := h.m.AdminStoreStats(ctx)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.GetStoreStatsResponse{
		TotalStores: stats.Total, KycAwaitingReviewStores: stats.KYCAwaitingReview, KycApprovedStores: stats.KYCApproved,
		KycRejectedStores: stats.KYCRejected, NewStoresThisMonth: stats.NewThisMonth,
	}), nil
}

func (h *Admin) BatchGetStores(ctx context.Context, req *connect.Request[adminpb.BatchGetStoresRequest]) (*connect.Response[adminpb.BatchGetStoresResponse], error) {
	raw := req.Msg.GetIds()
	if len(raw) == 0 {
		return nil, rpc.DeveloperFieldError("ids", "ids needs at least one store id")
	}
	if len(raw) > maxBatchStores {
		return nil, rpc.DeveloperFieldError("ids", "ids accepts at most "+strconv.Itoa(maxBatchStores))
	}
	matched := make([]ids.StoreID, len(raw))
	for i, s := range raw {
		id, err := rpc.ParseEntityID[ids.StoreID]("ids", s)
		if err != nil {
			return nil, err
		}
		matched[i] = id
	}
	stores, err := h.m.StoresByIDs(ctx, matched)
	if err != nil {
		return nil, err
	}
	out := &adminpb.BatchGetStoresResponse{Stores: make([]*adminpb.Store, len(stores))}
	for i, st := range stores {
		if out.Stores[i], err = h.toStore(st); err != nil {
			return nil, err
		}
	}
	return connect.NewResponse(out), nil
}

func (h *Admin) GetStore(ctx context.Context, req *connect.Request[adminpb.GetStoreRequest]) (*connect.Response[adminpb.GetStoreResponse], error) {
	id, err := rpc.ParseEntityID[ids.StoreID]("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	state, err := h.sanctions.StoreWithActiveMeasures(ctx, id)
	if err != nil {
		return nil, err
	}
	store, err := h.toStore(state.Store)
	if err != nil {
		return nil, err
	}
	active, err := measurepb.AdminMeasures(ctx, h.links, state.Active)
	if err != nil {
		return nil, err
	}
	out := &adminpb.GetStoreResponse{
		Store: store, ActiveMeasures: active,
		CanCreateTermination:          len(state.Terminations) > 0,
		CanCreateMeasure:              len(state.CreateMeasure) == 0,
		CreateMeasureUnavailabilities: toStoreActionUnavailabilities(state.CreateMeasure, model.StoreActionCreateMeasure),
	}
	for _, option := range state.Terminations {
		out.AvailableTerminations = append(out.AvailableTerminations, measurepb.ToTerminationOption(option))
	}
	application, ok, err := h.m.StoreKYC(ctx, id)
	if err != nil {
		return nil, err
	}
	if ok {
		out.Kyc = &adminpb.KYCSummary{
			ApplicationId: application.ID.String(), Status: rpc.EnumToProto[pb.KYCStatus](application.Status),
		}
		if application.SubmittedAt != nil {
			out.Kyc.SubmitTime = timestamppb.New(*application.SubmittedAt)
		}
		if application.DecidedAt != nil {
			out.Kyc.DecideTime = timestamppb.New(*application.DecidedAt)
		}
		out.Kyc.DecideDeadline = rpc.ToDeadline(application.DecideDeadline)
	}
	return connect.NewResponse(out), nil
}

var revealContactPaths = rpc.FieldPaths{"reason": "reason", "case_reference": "case_reference"}

func (h *Admin) RevealStoreContact(ctx context.Context, req *connect.Request[adminpb.RevealStoreContactRequest]) (*connect.Response[adminpb.RevealStoreContactResponse], error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityID[ids.StoreID]("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	grounds := reveal.ContactGrounds{
		Reason:        rpc.EnumFromProto[reveal.ContactReason](req.Msg.GetReason()),
		CaseReference: req.Msg.GetCaseReference(),
	}
	s, err := h.m.AdminRevealContact(ctx, adminaudit.Actor{AdminID: admin, Action: req.Spec().Procedure}, id, grounds)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, revealContactPaths)
	}
	out := &adminpb.RevealStoreContactResponse{
		ContactName: deref(s.ContactName), ContactMobile: deref(s.ContactMobile), ContactPhone: deref(s.ContactPhone),
	}
	if s.Address != nil {
		out.Address = postal.ToProto(*s.Address)
	}
	return connect.NewResponse(out), nil
}

func toStoreActionUnavailabilities(reasons []model.StoreActionUnavailableReason, action model.StoreAction) []*adminpb.StoreActionUnavailability {
	var out []*adminpb.StoreActionUnavailability
	for _, r := range reasons {
		item := &adminpb.StoreActionUnavailability{Reason: rpc.EnumToProto[adminpb.StoreActionUnavailableReason](r)}
		if msg := model.StoreActionUnavailableText(r, action); msg.String() != "" {
			item.Message = rpc.LocalizedMessage(msg)
		}
		out = append(out, item)
	}
	return out
}
