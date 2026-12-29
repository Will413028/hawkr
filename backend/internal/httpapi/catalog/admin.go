package catalog

import (
	"context"
	"fmt"
	"slices"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/catalog/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/catalog/v1alpha1/catalogv1alpha1connect"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/catalog/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/evidencepb"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Admin struct {
	m      AdminModule
	images rpc.Images
}

var _ catalogv1alpha1connect.CatalogAdminServiceHandler = (*Admin)(nil)

func NewAdmin(m AdminModule, images rpc.Images) (*Admin, error) {
	if m == nil {
		return nil, fmt.Errorf("httpapi/catalog：需要 catalog 模組")
	}
	return &Admin{m: m, images: images}, nil
}

func (h *Admin) ListProducts(ctx context.Context, req *connect.Request[adminpb.ListProductsRequest]) (*connect.Response[adminpb.ListProductsResponse], error) {
	msg := req.Msg
	if _, err := rpc.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	if err := checkPageSize(msg.GetPageSize()); err != nil {
		return nil, err
	}
	query := normalizeQuery(msg.GetQuery())
	if err := tooLong(uitext.LocaleFrom(ctx), "query", query, maxAdminQueryRunes); err != nil {
		return nil, err
	}
	f := catalog.AdminFilter{Query: query}
	if raw := msg.GetStoreId(); raw != "" {
		id, err := rpc.ParseID("store_id", raw)
		if err != nil {
			return nil, err
		}
		f.StoreID = &id
	}
	if msg.GetStatus() != pb.ProductStatus_PRODUCT_STATUS_UNSPECIFIED {
		f.Status = rpc.EnumFromProto[catalog.ProductStatus](msg.GetStatus())
	}
	scope := rpc.FilterScope(catalogv1alpha1connect.CatalogAdminServiceListProductsProcedure, query, msg.GetStoreId(), msg.GetStatus().String())
	after, err := decodeCursor(scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, total, err := h.m.ListAdminProducts(ctx, f, after, msg.GetPageSize())
	if err != nil {
		return nil, failure(ctx, err, rpc.FieldPaths{"Status": "status"})
	}
	out := make([]*adminpb.ProductSummary, len(page.Items))
	for i, s := range page.Items {
		if err := rpc.ObjectKey(s.CoverKey); err != nil {
			return nil, err
		}
		amounts := rpc.NewAmounts(s.Currency)
		out[i] = &adminpb.ProductSummary{
			Id: s.ID.String(), StoreId: rpc.FormatID(s.StoreID), Title: s.Title, Status: rpc.EnumToProto[pb.ProductStatus](s.Status),
			CoverImage: h.images.Image(s.CoverKey), MinPrice: amounts.Of(s.MinPrice), MaxPrice: amounts.Of(s.MaxPrice),
			FirstPublishTime: optTime(s.FirstPublishedAt), CreateTime: timestamppb.New(s.CreatedAt), CategoryId: s.CategoryID.String(),
		}
		if err := amounts.Err(); err != nil {
			return nil, err
		}
	}
	return connect.NewResponse(&adminpb.ListProductsResponse{Products: out, NextPageToken: nextToken(scope, page.Next), TotalSize: total}), nil
}

func (h *Admin) GetProductStats(ctx context.Context, req *connect.Request[adminpb.GetProductStatsRequest]) (*connect.Response[adminpb.GetProductStatsResponse], error) {
	if _, err := rpc.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	var storeID *int64
	if raw := req.Msg.GetStoreId(); raw != "" {
		id, err := rpc.ParseID("store_id", raw)
		if err != nil {
			return nil, err
		}
		storeID = &id
	}
	stats, err := h.m.AdminProductStats(ctx, storeID)
	if err != nil {
		return nil, failure(ctx, err, noPaths)
	}
	return connect.NewResponse(&adminpb.GetProductStatsResponse{
		TotalProducts: stats.Total, DraftProducts: stats.Draft, ActiveProducts: stats.Active, ArchivedProducts: stats.Archived,
	}), nil
}

func (h *Admin) GetProduct(ctx context.Context, req *connect.Request[adminpb.GetProductRequest]) (*connect.Response[adminpb.GetProductResponse], error) {
	if _, err := rpc.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	id, err := rpc.ParseUUID("product_id", req.Msg.GetProductId())
	if err != nil {
		return nil, err
	}
	p, err := h.m.AdminProduct(ctx, id)
	if err != nil {
		return nil, failure(ctx, err, noPaths)
	}
	v, err := newView(h.images, p, false)
	if err != nil {
		return nil, err
	}
	amounts := rpc.NewAmounts(p.Currency)
	product := &adminpb.Product{
		Id: p.ID.String(), StoreId: rpc.FormatID(p.StoreID), CategoryId: p.CategoryID.String(), Title: p.Title,
		Status: rpc.EnumToProto[pb.ProductStatus](p.Status), FirstPublishTime: optTime(p.FirstPublishedAt),
		MinPrice: amounts.Of(p.MinPrice), MaxPrice: amounts.Of(p.MaxPrice), SalesCount: p.SalesCount, FavoriteCount: p.FavoriteCount,
		RatingAverage: rating(p.RatingAverage, p.ReviewCount), ReviewCount: p.ReviewCount,
		Gallery: v.gallery, Description: v.description, Axes: v.axes, Skus: v.skus, Hashtags: v.hashtags,
		CreateTime: timestamppb.New(p.CreatedAt), UpdateTime: timestamppb.New(p.UpdatedAt),
	}
	if err := amounts.Err(); err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.GetProductResponse{Product: product}), nil
}

func (h *Admin) GetEvidenceSnapshot(ctx context.Context, req *connect.Request[adminpb.GetEvidenceSnapshotRequest]) (*connect.Response[adminpb.GetEvidenceSnapshotResponse], error) {
	if _, err := rpc.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	msg := req.Msg
	snapshotID, err := rpc.ParseUUID("snapshot_id", msg.GetSnapshotId())
	if err != nil {
		return nil, err
	}
	snapshot, err := h.m.GetEvidenceSnapshot(ctx, snapshotID)
	if err != nil {
		return nil, failure(ctx, err, noPaths)
	}
	out, err := EvidenceSnapshotPB(snapshot)
	if err != nil {
		return nil, err
	}
	for _, image := range out.GetGallery() {
		image.ViewUri = ""
	}
	for _, block := range out.GetDescription() {
		if image := block.GetImage(); image != nil {
			image.ViewUri = ""
		}
	}
	return connect.NewResponse(&adminpb.GetEvidenceSnapshotResponse{Snapshot: out}), nil
}

func EvidenceSnapshotPB(snapshot catalog.EvidenceSnapshot) (*adminpb.EvidenceSnapshot, error) {
	image := func(x catalog.EvidenceSnapshotImage) *adminpb.EvidenceImage {
		return evidencepb.Image(snapshot.ID, x.OriginalAssetID, x.SecureAssetID, x.Alt, x.RepostDetectable())
	}
	gallery := make([]*adminpb.EvidenceImage, 0, len(snapshot.Content.Gallery))
	for _, item := range snapshot.Content.Gallery {
		gallery = append(gallery, image(item))
	}
	description := make([]*adminpb.EvidenceBlock, 0, len(snapshot.Content.Description))
	for _, block := range snapshot.Content.Description {
		view := &adminpb.EvidenceBlock{}
		switch block.Kind {
		case catalog.BlockParagraph:
			view.Block = &adminpb.EvidenceBlock_Paragraph{Paragraph: block.Text}
		case catalog.BlockImage:
			if block.Image == nil {
				return nil, fmt.Errorf("httpapi/catalog: evidence image block is missing its image")
			}
			view.Block = &adminpb.EvidenceBlock_Image{Image: image(*block.Image)}
		case catalog.BlockList:
			view.Block = &adminpb.EvidenceBlock_BulletList{BulletList: &pb.BulletList{Items: slices.Clone(block.Items)}}
		case catalog.BlockTable:
			rows := make([]*pb.TableRow, 0, len(block.Rows))
			for _, row := range block.Rows {
				rows = append(rows, &pb.TableRow{Cells: slices.Clone(row)})
			}
			view.Block = &adminpb.EvidenceBlock_Table{Table: &pb.Table{Rows: rows}}
		default:
			return nil, fmt.Errorf("httpapi/catalog: unsupported evidence block kind %q", block.Kind)
		}
		description = append(description, view)
	}
	axes := make([]*pb.OptionAxis, 0, len(snapshot.Content.Axes))
	for _, axis := range snapshot.Content.Axes {
		axes = append(axes, &pb.OptionAxis{Name: axis.Name, Values: slices.Clone(axis.Values)})
	}
	amounts := rpc.NewAmounts(snapshot.Content.Currency)
	skus := make([]*adminpb.EvidenceSku, 0, len(snapshot.Content.Skus))
	for _, sku := range snapshot.Content.Skus {
		skus = append(skus, &adminpb.EvidenceSku{Option1: sku.Option1, Option2: sku.Option2, Price: amounts.Of(sku.Price), CompareAtPrice: amounts.Opt(sku.CompareAtPrice)})
	}
	hashtags := make([]*pb.ProductHashtag, 0, len(snapshot.Content.Hashtags))
	for _, hashtag := range snapshot.Content.Hashtags {
		hashtags = append(hashtags, &pb.ProductHashtag{Name: hashtag.Name, Display: hashtag.Display})
	}
	minPrice, maxPrice := amounts.Of(snapshot.Content.MinPrice), amounts.Of(snapshot.Content.MaxPrice)
	if err := amounts.Err(); err != nil {
		return nil, err
	}
	return &adminpb.EvidenceSnapshot{
		SnapshotId: snapshot.ID.String(), ProductId: snapshot.ProductID.String(), StoreId: rpc.FormatID(snapshot.StoreID),
		ContentVersion: snapshot.ContentVersion, CapturedAt: timestamppb.New(snapshot.CapturedAt),
		Title: snapshot.Content.Title, CategoryId: snapshot.Content.CategoryID.String(), MinPrice: minPrice, MaxPrice: maxPrice,
		Gallery: gallery, Description: description, Axes: axes, Skus: skus, Hashtags: hashtags,
	}, nil
}
