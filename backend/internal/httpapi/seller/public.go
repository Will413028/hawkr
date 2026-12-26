package seller

import (
	"context"
	"fmt"
	"strconv"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1/sellerv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	modcatalog "github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

type PublicModule interface {
	PublicStoreByCode(ctx context.Context, storeCode int64) (model.PublicStore, error)
	ListPublicStores(ctx context.Context, in model.ListPublicStoresInput) (model.PublicStorePage, error)
	StoreCards(ctx context.Context, storeIDs []int64) ([]model.StoreCard, error)
	CurrentStore(ctx context.Context, accountID int64) (model.Store, error)
}

type ViewRecorder interface {
	RecordProductView(ctx context.Context, productID uuid.UUID, v modcatalog.ProductViewer) error
}

type FollowerCounts interface {
	SubscriberCounts(ctx context.Context, storeIDs []int64) (map[int64]int64, error)
}

type RatingStats struct {
	Count   int64
	Average float64
}

type Ratings interface {
	StoreRatingStats(ctx context.Context, storeIDs []int64) (map[int64]RatingStats, error)
}

const maxBatchStores = model.MaxBatchSize

type Public struct {
	m      PublicModule
	views  ViewRecorder
	stats  *StatsSource
	images rpc.Images
	web    rpc.WebOrigin
}

var _ sellerv1alpha1connect.SellerPublicServiceHandler = (*Public)(nil)

func NewPublic(m PublicModule, views ViewRecorder, stats *StatsSource, images rpc.Images, web rpc.WebOrigin) (*Public, error) {
	if stats == nil {
		return nil, ErrStatsSourceRequired
	}
	if web.IsZero() {
		return nil, ErrWebOriginRequired
	}
	return &Public{m: m, views: views, stats: stats, images: images, web: web}, nil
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
	code, err := rpc.ParseID("store_code", req.Msg.GetStoreCode())
	if err != nil {
		return nil, err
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
		Id: rpc.FormatID(s.StoreID), StoreCode: rpc.FormatID(s.StoreCode), StoreName: s.StoreName,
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
	scope := rpc.FilterScope(sellerv1alpha1connect.SellerPublicServiceListStoresProcedure)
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
	ids := make([]int64, len(raw))
	for i, s := range raw {
		id, err := rpc.ParseID("ids", s)
		if err != nil {
			return nil, err
		}
		ids[i] = id
	}
	cards, err := h.m.StoreCards(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := &pb.BatchGetStoresResponse{Stores: make([]*commonpb.StoreCard, len(cards))}
	storeIDs := make([]int64, len(cards))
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
	productID, err := rpc.ParseUUID("product_id", req.Msg.GetProductId())
	if err != nil {
		return nil, err
	}
	done := connect.NewResponse(&pb.RecordProductViewResponse{})
	v := modcatalog.ProductViewer{IP: rpc.ClientIPFrom(ctx), UserAgent: req.Header().Get("User-Agent")}
	if p, ok := rpc.PrincipalFrom(ctx); ok {
		if p.Kind != identity.PrincipalAccount {
			return done, nil
		}
		v.AccountID = p.ID
		current, err := h.m.CurrentStore(ctx, p.ID)
		switch {
		case apperr.KindOf(err) == apperr.KindNotFound:
		case err != nil:
			return nil, err
		default:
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
