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
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

// Admin 實作 CatalogAdminService：後台的唯讀查詢（全站、任何狀態、沒刪除）。權限宣告在 httpapi/adminauth（catalog.products.list、catalog.products.get）；
// 唯讀，沒有稽核紀錄。
type Admin struct {
	m      AdminModule
	images rpc.Images
}

var _ catalogv1alpha1connect.CatalogAdminServiceHandler = (*Admin)(nil)

// NewAdmin 建立後台的 handler。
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
	if err := tooLong("query", query, maxAdminQueryRunes); err != nil {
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
	scope := rpc.FilterScope(catalogv1alpha1connect.CatalogAdminServiceListProductsProcedure, query, msg.GetStoreId())
	after, err := decodeCursor(scope, msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	page, total, err := h.m.ListAdminProducts(ctx, f, after, msg.GetPageSize())
	if err != nil {
		return nil, failure(err, noPaths)
	}
	out := make([]*adminpb.ProductSummary, len(page.Items))
	for i, s := range page.Items {
		if err := rpc.ObjectKey(s.CoverKey); err != nil {
			return nil, err
		}
		out[i] = &adminpb.ProductSummary{
			Id: s.ID.String(), StoreId: rpc.FormatID(s.StoreID), Title: s.Title, Status: rpc.EnumToProto[pb.ProductStatus](s.Status),
			CoverImage: h.images.Image(s.CoverKey), MinPrice: s.MinPrice, MaxPrice: s.MaxPrice,
			FirstPublishTime: optTime(s.FirstPublishedAt), CreateTime: timestamppb.New(s.CreatedAt),
		}
	}
	return connect.NewResponse(&adminpb.ListProductsResponse{Products: out, NextPageToken: nextToken(scope, page.Next), TotalSize: total}), nil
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
		return nil, failure(err, noPaths)
	}
	v, err := newView(h.images, p, false)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.GetProductResponse{Product: &adminpb.Product{
		Id: p.ID.String(), StoreId: rpc.FormatID(p.StoreID), CategoryId: p.CategoryID.String(), Title: p.Title,
		Status: rpc.EnumToProto[pb.ProductStatus](p.Status), FirstPublishTime: optTime(p.FirstPublishedAt),
		MinPrice: p.MinPrice, MaxPrice: p.MaxPrice, SalesCount: p.SalesCount, FavoriteCount: p.FavoriteCount,
		RatingAverage: rating(p.RatingAverage, p.ReviewCount), ReviewCount: p.ReviewCount,
		Gallery: v.gallery, Description: v.description, Axes: v.axes, Skus: v.skus, Hashtags: v.hashtags,
		CreateTime: timestamppb.New(p.CreatedAt), UpdateTime: timestamppb.New(p.UpdatedAt),
	}}), nil
}

func (h *Admin) GetEvidenceSnapshot(ctx context.Context, req *connect.Request[adminpb.GetEvidenceSnapshotRequest]) (*connect.Response[adminpb.GetEvidenceSnapshotResponse], error) {
	if _, err := rpc.RequireAdmin(ctx); err != nil {
		return nil, err
	}
	msg := req.Msg
	source := ""
	switch msg.GetSource() {
	case adminpb.EvidenceSource_EVIDENCE_SOURCE_MEASURE:
		source = "MEASURE"
	case adminpb.EvidenceSource_EVIDENCE_SOURCE_AUTHORITY_ORDER:
		source = "AUTHORITY_ORDER"
	case adminpb.EvidenceSource_EVIDENCE_SOURCE_UNSPECIFIED:
		return nil, rpc.WithFieldPaths(apperr.InvalidInputOn([]string{"Source"}, "必須指定有效的證據來源"), rpc.FieldPaths{"Source": "source"})
	default:
		return nil, rpc.WithFieldPaths(apperr.InvalidInputOn([]string{"Source"}, "必須指定有效的證據來源"), rpc.FieldPaths{"Source": "source"})
	}
	sourceID, err := rpc.ParseUUID("source_id", msg.GetSourceId())
	if err != nil {
		return nil, err
	}
	productID, err := rpc.ParseUUID("product_id", msg.GetProductId())
	if err != nil {
		return nil, err
	}
	snapshot, err := h.m.GetEvidenceSnapshot(ctx, source, sourceID, productID)
	if err != nil {
		return nil, failure(err, noPaths)
	}
	image := func(originalID, secureID string, alt string) *adminpb.EvidenceImage {
		return &adminpb.EvidenceImage{OriginalAssetId: originalID, SecureAssetId: secureID, Alt: alt}
	}
	gallery := make([]*adminpb.EvidenceImage, 0, len(snapshot.Content.Gallery))
	for _, item := range snapshot.Content.Gallery {
		gallery = append(gallery, image(item.OriginalAssetID.String(), item.SecureAssetID.String(), item.Alt))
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
			view.Block = &adminpb.EvidenceBlock_Image{Image: image(block.Image.OriginalAssetID.String(), block.Image.SecureAssetID.String(), block.Image.Alt)}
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
	skus := make([]*adminpb.EvidenceSku, 0, len(snapshot.Content.Skus))
	for _, sku := range snapshot.Content.Skus {
		skus = append(skus, &adminpb.EvidenceSku{Option1: sku.Option1, Option2: sku.Option2, Price: sku.Price, CompareAtPrice: sku.CompareAtPrice})
	}
	hashtags := make([]*pb.ProductHashtag, 0, len(snapshot.Content.Hashtags))
	for _, hashtag := range snapshot.Content.Hashtags {
		hashtags = append(hashtags, &pb.ProductHashtag{Name: hashtag.Name, Display: hashtag.Display})
	}
	var retainUntil *timestamppb.Timestamp
	if snapshot.RetainUntil != nil {
		retainUntil = timestamppb.New(*snapshot.RetainUntil)
	}
	sourceValue := adminpb.EvidenceSource_EVIDENCE_SOURCE_UNSPECIFIED
	switch snapshot.Source {
	case "MEASURE":
		sourceValue = adminpb.EvidenceSource_EVIDENCE_SOURCE_MEASURE
	case "AUTHORITY_ORDER":
		sourceValue = adminpb.EvidenceSource_EVIDENCE_SOURCE_AUTHORITY_ORDER
	}
	return connect.NewResponse(&adminpb.GetEvidenceSnapshotResponse{Snapshot: &adminpb.EvidenceSnapshot{
		Source: sourceValue, SourceId: snapshot.SourceID.String(), ProductId: snapshot.ProductID.String(), StoreId: rpc.FormatID(snapshot.StoreID),
		ContentVersion: snapshot.ContentVersion, CapturedAt: timestamppb.New(snapshot.CapturedAt), RetainUntil: retainUntil,
		Title: snapshot.Content.Title, CategoryId: snapshot.Content.CategoryID.String(), MinPrice: snapshot.Content.MinPrice, MaxPrice: snapshot.Content.MaxPrice,
		Gallery: gallery, Description: description, Axes: axes, Skus: skus, Hashtags: hashtags,
	}}), nil
}
