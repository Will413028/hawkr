package discovery

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"uuid"

	"connectrpc.com/connect"
	"golang.org/x/sync/errgroup"

	catalogpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/discovery/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/discovery/v1/discoveryv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
	modcatalog "github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/discovery"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const DefaultMaxResults = 10
const homeBlockProductPageSize int32 = 20

type Ranking interface {
	RecommendedSellers(ctx context.Context, limit int) (discovery.Recommendation, error)
}

type Home interface {
	HomeLayout(ctx context.Context) (discovery.HomeLayout, error)
}

type CollectionFirstPager interface {
	CollectionFirstPage(ctx context.Context, id uuid.UUID, size int32) ([]*catalogpb.ProductSummary, string, error)
}

type Cards interface {
	StoreCards(ctx context.Context, storeIDs []ids.StoreID) ([]seller.StoreCard, error)
}

type FollowerCounts interface {
	SubscriberCounts(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]int64, error)
}

type Public struct {
	ranking   Ranking
	home      Home
	products  CollectionFirstPager
	cards     Cards
	followers FollowerCounts
	stats     *httpseller.StatsSource
	images    rpc.Images
	log       *slog.Logger
}

var _ discoveryv1connect.DiscoveryPublicServiceHandler = (*Public)(nil)

func NewPublic(ranking Ranking, home Home, products CollectionFirstPager, cards Cards, followers FollowerCounts, stats *httpseller.StatsSource, images rpc.Images, log *slog.Logger) (*Public, error) {
	if stats == nil {
		return nil, httpseller.ErrStatsSourceRequired
	}
	if home == nil || products == nil {
		return nil, fmt.Errorf("httpapi/discovery：需要首頁與 catalog 集合商品讀取")
	}
	required.Deps("discovery.NewPublic", map[string]bool{"Logger": log == nil})
	return &Public{ranking: ranking, home: home, products: products, cards: cards, followers: followers, stats: stats, images: images, log: log}, nil
}

func (h *Public) SuggestRecommendedSellers(ctx context.Context, req *connect.Request[pb.SuggestRecommendedSellersRequest]) (*connect.Response[pb.SuggestRecommendedSellersResponse], error) {
	limit := int(req.Msg.GetMaxResults())
	switch {
	case limit == 0:
		limit = DefaultMaxResults
	case limit < 0:
		return nil, rpc.DeveloperFieldError("max_results", "max_results must not be negative")
	case limit > discovery.MaxLimit:
		limit = discovery.MaxLimit
	}
	rec, err := h.ranking.RecommendedSellers(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := &pb.SuggestRecommendedSellersResponse{Sellers: make([]*pb.RecommendedSeller, 0, len(rec.Sellers))}
	if len(rec.Sellers) == 0 {
		if rec.ComputedAt == nil {
			h.log.WarnContext(ctx, "discovery.ranking_never_computed")
		}
		return connect.NewResponse(out), nil
	}
	matched := make([]ids.StoreID, len(rec.Sellers))
	for i, s := range rec.Sellers {
		matched[i] = s.StoreID
	}
	cards, err := h.cards.StoreCards(ctx, matched)
	if err != nil {
		return nil, err
	}
	cardOf := make(map[ids.StoreID]seller.StoreCard, len(cards))
	for _, c := range cards {
		cardOf[c.StoreID] = c
	}
	followers, err := h.followers.SubscriberCounts(ctx, matched)
	if err != nil {
		h.log.WarnContext(ctx, "discovery.follower_count_unavailable", "error", err)
		followers = nil
	}
	var (
		kept     []discovery.RankedSeller
		keptIDs  []ids.StoreID
		keptCard []*commonpb.StoreCard
	)
	for _, s := range rec.Sellers {
		c, ok := cardOf[s.StoreID]
		if !ok || c.Status != seller.CardOpen {
			h.log.WarnContext(ctx, "discovery.ranked_store_without_card", "store_id", s.StoreID, "has_card", ok)
			continue
		}
		store, err := httpseller.ToStoreCard(h.images, c)
		if err != nil {
			return nil, err
		}
		kept, keptIDs, keptCard = append(kept, s), append(keptIDs, s.StoreID), append(keptCard, store)
	}
	h.stats.RateCards(ctx, keptIDs, keptCard)
	for i, s := range kept {
		item := &pb.RecommendedSeller{Store: keptCard[i]}
		if n, ok := followers[s.StoreID]; ok {
			item.FollowerCount = count32(n)
		}
		out.Sellers = append(out.Sellers, item)
	}
	return connect.NewResponse(out), nil
}

func (h *Public) ListHomeBlocks(ctx context.Context, _ *connect.Request[pb.ListHomeBlocksRequest]) (*connect.Response[pb.ListHomeBlocksResponse], error) {
	layout, err := h.home.HomeLayout(ctx)
	if err != nil {
		return nil, err
	}
	locale := uitext.LocaleFrom(ctx)
	out := &pb.ListHomeBlocksResponse{Blocks: make([]*pb.HomeBlock, 0, len(layout.Blocks))}
	results := make([]homeCollectionResult, len(layout.Blocks))
	collectionCount := 0
	var group errgroup.Group
	group.SetLimit(discovery.MaxHomeBlocks)
	for index, block := range layout.Blocks {
		if block.Kind != discovery.HomeBlockCollection {
			continue
		}
		collectionCount++
		id := *block.CollectionID
		group.Go(func() error {
			products, nextPageToken, err := h.products.CollectionFirstPage(ctx, id, homeBlockProductPageSize)
			results[index] = homeCollectionResult{products: products, nextPageToken: nextPageToken, err: err}
			if err != nil && !errors.Is(err, modcatalog.ErrCollectionNotFound) {
				h.log.WarnContext(ctx, "discovery.collection_unavailable", "collection_id", id.String(), "error", err)
			}
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	failedCollections := 0
	for index, block := range layout.Blocks {
		item := &pb.HomeBlock{
			Position: block.Position, Kind: homeBlockKind(block.Kind),
			Title: localizedHomeText(block.TitleZhTW, block.TitleEn, locale),
			Intro: localizedHomeText(block.IntroZhTW, block.IntroEn, locale),
		}
		if block.CollectionID != nil {
			id := block.CollectionID.String()
			item.CollectionId = &id
		}
		if block.Kind == discovery.HomeBlockCollection {
			result := results[index]
			if errors.Is(result.err, modcatalog.ErrCollectionNotFound) || result.err == nil && len(result.products) == 0 {
				continue
			}
			if result.err != nil {
				failedCollections++
				out.Partial = true
				continue
			}
			item.Products = result.products
			item.NextPageToken = result.nextPageToken
		}
		out.Blocks = append(out.Blocks, item)
	}
	if collectionCount > 0 && failedCollections == collectionCount {
		return nil, apperr.ForUser(apperr.KindUnavailable, text.DiscoveryHomeProductsUnavailable(uitext.LocaleFrom(ctx)))
	}
	return connect.NewResponse(out), nil
}

type homeCollectionResult struct {
	products      []*catalogpb.ProductSummary
	nextPageToken string
	err           error
}

func homeBlockKind(kind discovery.HomeBlockKind) pb.HomeBlockKind {
	switch kind {
	case discovery.HomeBlockCollection:
		return pb.HomeBlockKind_HOME_BLOCK_KIND_COLLECTION
	case discovery.HomeBlockRecommendedSellers:
		return pb.HomeBlockKind_HOME_BLOCK_KIND_RECOMMENDED_SELLERS
	case discovery.HomeBlockPosts:
		return pb.HomeBlockKind_HOME_BLOCK_KIND_POSTS
	default:
		return pb.HomeBlockKind_HOME_BLOCK_KIND_UNSPECIFIED
	}
}

func localizedHomeText(zhTW, en string, locale uitext.Locale) string {
	if locale == uitext.EN {
		return en
	}
	return zhTW
}

func count32(n int64) *int32 {
	if n < 0 || n > math.MaxInt32 {
		return nil
	}
	v := int32(n)
	return &v
}
