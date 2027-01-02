package seller

import (
	"context"
	"fmt"
	"strconv"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1/sellerv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	modcatalog "github.com/Will413028/hawkr/backend/internal/modules/catalog"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

type PublicModule interface {
	PublicStoreByCode(ctx context.Context, storeCode int64) (model.PublicStore, error)
	ListPublicStores(ctx context.Context, in model.ListPublicStoresInput) (model.PublicStorePage, error)
	StoreCards(ctx context.Context, storeIDs []ids.StoreID) ([]model.StoreCard, error)
}

type ViewRecorder interface {
	RecordProductView(ctx context.Context, productID ids.ProductID, v modcatalog.ProductViewer) error
}

type FollowerCounts interface {
	SubscriberCounts(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]int64, error)
}

type RatingStats struct {
	Count   int64
	Average float64
}

type Ratings interface {
	StoreRatingStats(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]RatingStats, error)
}

const maxBatchStores = model.MaxBatchSize

type Public struct {
	m      PublicModule
	caller rpc.Caller
	views  ViewRecorder
	stats  *StatsSource
	images rpc.Images
	web    rpc.WebOrigin
}

var _ sellerv1connect.SellerPublicServiceHandler = (*Public)(nil)

func NewPublic(m PublicModule, caller rpc.Caller, views ViewRecorder, stats *StatsSource, images rpc.Images, web rpc.WebOrigin) (*Public, error) {
	if err := rpc.CheckSellerDeclarations("httpapi/seller", publicDeclarations, publicServiceDescriptor()); err != nil {
		return nil, err
	}
	if stats == nil {
		return nil, ErrStatsSourceRequired
	}
	if web.IsZero() {
		return nil, ErrWebOriginRequired
	}
	return &Public{m: m, caller: caller, views: views, stats: stats, images: images, web: web}, nil
}

func (h *Public) GetSellerAgreements(context.Context, *connect.Request[pb.GetSellerAgreementsRequest]) (*connect.Response[pb.GetSellerAgreementsResponse], error) {
	kinds := model.AgreementKinds()
	out := make([]*pb.SellerAgreement, 0, len(kinds))
	for _, k := range kinds {
		a, ok := model.CurrentAgreement(k)
		if !ok {
			return nil, fmt.Errorf("httpapi/seller：文件種類 %q 沒有現行版本", k)
		}
		u, err := h.web.URL(a.URL)
		if err != nil {
			return nil, fmt.Errorf("httpapi/seller：文件種類 %q：%w", k, err)
		}
		out = append(out, &pb.SellerAgreement{Kind: rpc.EnumToProto[pb.AgreementKind](k), Version: a.Version, Url: u})
	}
	return connect.NewResponse(&pb.GetSellerAgreementsResponse{Agreements: out}), nil
}

func (h *Public) GetStore(ctx context.Context, req *connect.Request[pb.GetStoreRequest]) (*connect.Response[pb.GetStoreResponse], error) {
	code, err := strconv.ParseInt(req.Msg.GetStoreCode(), 10, 64)
	if err != nil || code <= 0 {
		return nil, rpc.DeveloperFieldError("store_code", "store_code must be a valid ID")
	}
	s, err := h.m.PublicStoreByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	store, err := h.toPublicStore(s)
	if err != nil {
		return nil, err
	}
	out := &pb.GetStoreResponse{Store: store}
	out.Stats = h.stats.Store(ctx, s.StoreID)
	return connect.NewResponse(out), nil
}

func (h *Public) toPublicStore(s model.PublicStore) (*pb.PublicStore, error) {
	out := &pb.PublicStore{
		Id: s.StoreID.String(), StoreCode: strconv.FormatInt(s.StoreCode, 10), StoreName: s.StoreName,
		Description: deref(s.Description), RegionCode: regionOf(s.Address), AdministrativeArea: areaOf(s.Address), Locality: localityOf(s.Address), Prize: deref(s.Prize), WebsiteUrl: deref(s.WebsiteURL),
		UpdateTime: timestamppb.New(s.UpdateTime),
	}
	if s.LogoKey != nil {
		if err := rpc.ObjectKey(*s.LogoKey); err != nil {
			return nil, err
		}
		out.Logo = h.images.Image(*s.LogoKey)
	}
	if s.CoverKey != nil {
		if err := rpc.ObjectKey(*s.CoverKey); err != nil {
			return nil, err
		}
		out.CoverImage = h.images.Image(*s.CoverKey)
	}
	return out, nil
}

func (h *Public) ListStores(ctx context.Context, req *connect.Request[pb.ListStoresRequest]) (*connect.Response[pb.ListStoresResponse], error) {
	scope := rpc.FilterScope(sellerv1connect.SellerPublicServiceListStoresProcedure)
	after, err := rpc.ValidCursor[model.PublicStoreCursor](scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.m.ListPublicStores(ctx, model.ListPublicStoresInput{PageSize: req.Msg.GetPageSize(), After: after})
	if err != nil {
		return nil, err
	}
	out := &pb.ListStoresResponse{Stores: make([]*pb.PublicStore, len(page.Items))}
	for i, s := range page.Items {
		if out.Stores[i], err = h.toPublicStore(s); err != nil {
			return nil, err
		}
	}
	if page.Next != nil {
		out.NextPageToken = rpc.TokenFor(scope, page.Next)
	}
	return connect.NewResponse(out), nil
}

func (h *Public) BatchGetStores(ctx context.Context, req *connect.Request[pb.BatchGetStoresRequest]) (*connect.Response[pb.BatchGetStoresResponse], error) {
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
	cards, err := h.m.StoreCards(ctx, matched)
	if err != nil {
		return nil, err
	}
	out := &pb.BatchGetStoresResponse{Stores: make([]*commonpb.StoreCard, len(cards))}
	storeIDs := make([]ids.StoreID, len(cards))
	for i, c := range cards {
		if out.Stores[i], err = ToStoreCard(h.images, c); err != nil {
			return nil, err
		}
		storeIDs[i] = c.StoreID
	}
	h.stats.RateCards(ctx, storeIDs, out.Stores)
	return connect.NewResponse(out), nil
}

func (h *Public) RecordProductView(ctx context.Context, req *connect.Request[pb.RecordProductViewRequest]) (*connect.Response[pb.RecordProductViewResponse], error) {
	productID, err := rpc.ParseEntityUUID[ids.ProductID]("product_id", req.Msg.GetProductId())
	if err != nil {
		return nil, err
	}
	done := connect.NewResponse(&pb.RecordProductViewResponse{})
	v := modcatalog.ProductViewer{IP: rpc.ClientIPFrom(ctx), UserAgent: req.Header().Get("User-Agent")}
	if rpc.BackOffice(ctx) {
		return done, nil
	}
	p, signedIn, err := h.caller.Viewer(ctx)
	if err != nil {
		return nil, err
	}
	if signedIn {
		v.AccountID = p.AccountID
		current, found, err := h.caller.OptionalStoreOf(ctx, p.AccountID)
		if err != nil {
			return nil, err
		}
		if found {
			v.OwnStoreID = current.StoreID
		}
	}
	if err := h.views.RecordProductView(ctx, productID, v); err != nil {
		return nil, err
	}
	return done, nil
}

func regionOf(a *postaladdr.Address) string {
	if a == nil {
		return ""
	}
	return a.RegionCode
}

func areaOf(a *postaladdr.Address) string {
	if a == nil {
		return ""
	}
	return a.AdministrativeArea
}

func localityOf(a *postaladdr.Address) string {
	if a == nil {
		return ""
	}
	return a.Locality
}
