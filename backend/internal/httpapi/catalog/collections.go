package catalog

import (
	"context"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/catalog/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/catalog/v1/catalogv1connect"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (h *Admin) ListCollections(ctx context.Context, req *connect.Request[adminpb.ListCollectionsRequest]) (*connect.Response[adminpb.ListCollectionsResponse], error) {
	if _, err := rpc.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	if err := checkPageSize(req.Msg.GetPageSize()); err != nil {
		return nil, err
	}
	scope := rpc.FilterScope(catalogv1connect.CatalogAdminServiceListCollectionsProcedure)
	after, err := decodeCursor(scope, req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, err := h.m.AdminListCollections(ctx, after, req.Msg.GetPageSize())
	if err != nil {
		return nil, failure(ctx, err, noPaths)
	}
	out := make([]*adminpb.Collection, len(page.Items))
	for i, c := range page.Items {
		if out[i], err = collectionProto(c); err != nil {
			return nil, err
		}
	}
	return connect.NewResponse(&adminpb.ListCollectionsResponse{Collections: out, NextPageToken: nextToken(scope, page.Next)}), nil
}

func (h *Admin) GetCollection(ctx context.Context, req *connect.Request[adminpb.GetCollectionRequest]) (*connect.Response[adminpb.GetCollectionResponse], error) {
	if _, err := rpc.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.CollectionID]("collection_id", req.Msg.GetCollectionId())
	if err != nil {
		return nil, err
	}
	c, err := h.m.AdminGetCollection(ctx, id)
	if err != nil {
		return nil, failure(ctx, err, noPaths)
	}
	proto, err := collectionProto(c)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.GetCollectionResponse{Collection: proto}), nil
}

func (h *Admin) CreateCollection(ctx context.Context, req *connect.Request[adminpb.CreateCollectionRequest]) (*connect.Response[adminpb.CreateCollectionResponse], error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	in, err := collectionInput(ctx, req.Msg.GetCollection())
	if err != nil {
		return nil, err
	}
	c, err := h.m.AdminCreateCollection(ctx, adminaudit.Actor{AdminID: admin, Action: req.Spec().Procedure}, in)
	if err != nil {
		return nil, failure(ctx, err, collectionPaths)
	}
	proto, err := collectionProto(c)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.CreateCollectionResponse{Collection: proto}), nil
}

func (h *Admin) UpdateCollection(ctx context.Context, req *connect.Request[adminpb.UpdateCollectionRequest]) (*connect.Response[adminpb.UpdateCollectionResponse], error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.CollectionID]("collection_id", req.Msg.GetCollectionId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	in, err := collectionInput(ctx, req.Msg.GetCollection())
	if err != nil {
		return nil, err
	}
	c, err := h.m.AdminUpdateCollection(ctx, adminaudit.Actor{AdminID: admin, Action: req.Spec().Procedure}, id, version, in)
	if err != nil {
		return nil, failure(ctx, err, collectionPaths)
	}
	proto, err := collectionProto(c)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.UpdateCollectionResponse{Collection: proto}), nil
}

func (h *Admin) DeleteCollection(ctx context.Context, req *connect.Request[adminpb.DeleteCollectionRequest]) (*connect.Response[adminpb.DeleteCollectionResponse], error) {
	admin, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.CollectionID]("collection_id", req.Msg.GetCollectionId())
	if err != nil {
		return nil, err
	}
	version, err := rpc.RequiredVersionField(req.Msg.GetEtag(), "etag")
	if err != nil {
		return nil, err
	}
	if err := h.m.AdminDeleteCollection(ctx, adminaudit.Actor{AdminID: admin, Action: req.Spec().Procedure}, id, version); err != nil {
		return nil, failure(ctx, err, collectionPaths)
	}
	return connect.NewResponse(&adminpb.DeleteCollectionResponse{}), nil
}

func collectionInput(ctx context.Context, in *adminpb.CollectionInput) (catalog.CollectionInput, error) {
	l := uitext.LocaleFrom(ctx)
	if in == nil {
		return catalog.CollectionInput{}, rpc.DeveloperFieldError("collection", "collection is required")
	}
	if err := tooLong(l, "collection.name", normalizeQuery(in.GetName()), maxCollectionName); err != nil {
		return catalog.CollectionInput{}, err
	}
	if err := tooMany(l, "collection.product_ids", len(in.GetProductIds()), maxCollectionProducts); err != nil {
		return catalog.CollectionInput{}, err
	}
	out := catalog.CollectionInput{Kind: rpc.EnumFromProto[catalog.CollectionKind](in.GetKind()), Name: in.GetName()}
	if in.GetRuleSort() == pb.ProductSort_PRODUCT_SORT_RELEVANCE {
		return catalog.CollectionInput{}, rpc.DeveloperFieldError("collection.rule_sort", "a collection cannot be sorted by relevance")
	}
	out.Sort = rpc.EnumFromProto[catalog.ProductSort](in.GetRuleSort())
	if in.GetRuleFilter() != nil {
		f, err := ruleFilter(ctx, "collection.rule_filter", in.GetRuleFilter())
		if err != nil {
			return catalog.CollectionInput{}, err
		}
		out.Filter = f
	}
	for _, raw := range in.GetProductIds() {
		id, err := rpc.ParseEntityUUID[ids.ProductID]("collection.product_ids", raw)
		if err != nil {
			return catalog.CollectionInput{}, err
		}
		out.ProductIDs = append(out.ProductIDs, id)
	}
	return out, nil
}

func collectionProto(c catalog.Collection) (*adminpb.Collection, error) {
	out := &adminpb.Collection{
		Id: c.ID.String(), Kind: rpc.EnumToProto[adminpb.CollectionKind](c.Kind), Name: c.Name, Etag: catalog.Etag(c.Version),
		CreateTime: timestamppb.New(c.CreatedAt), UpdateTime: timestamppb.New(c.UpdatedAt), ProductIds: uuidStrings(ids.UUIDs(c.ProductIDs)),
	}
	if c.Kind == catalog.CollectionRule {
		f := c.Filter
		amounts := rpc.NewAmounts(f.PriceCurrency)
		rf := &adminpb.CollectionRuleFilter{CategoryIds: uuidStrings(ids.UUIDs(f.CategoryIDs)), PriceMin: amounts.Opt(f.PriceMin), PriceMax: amounts.Opt(f.PriceMax), Hashtags: f.Hashtags, OnSale: f.OnSale}
		if err := amounts.Err(); err != nil {
			return nil, err
		}
		if f.HashtagAll {
			rf.HashtagMatch = pb.HashtagMatch_HASHTAG_MATCH_ALL
		}
		for _, id := range f.StoreIDs {
			rf.StoreIds = append(rf.StoreIds, id.String())
		}
		out.RuleFilter = rf
		out.RuleSort = rpc.EnumToProto[pb.ProductSort](c.Sort)
	}
	return out, nil
}

func uuidStrings(values []uuid.UUID) []string {
	out := make([]string, len(values))
	for i, id := range values {
		out[i] = id.String()
	}
	return out
}
