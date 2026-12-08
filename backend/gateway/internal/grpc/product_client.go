package grpc

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Will413028/hawkr/go-pkg/grpcclient"
	"github.com/Will413028/hawkr/go-pkg/identity"
	pb "github.com/Will413028/hawkr/go-pkg/proto/product"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

type ProductClient struct {
	conn   *grpc.ClientConn
	client pb.ProductServiceClient
}

func NewProductClient() (*ProductClient, error) {
	host := getEnvOrDefault("PRODUCT_SERVICE_HOST", "127.0.0.1")
	port := getEnvOrDefault("PRODUCT_SERVICE_GRPC_PORT", "9913")
	target := fmt.Sprintf("%s:%s", host, port)

	conn, err := grpcclient.Dial(target, DefaultDialOpts()...)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to product service at %s: %w", target, err)
	}

	zap.S().Infof("Connected to product gRPC service at %s", target)

	return &ProductClient{
		conn:   conn,
		client: pb.NewProductServiceClient(conn),
	}, nil
}

func (c *ProductClient) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

func (c *ProductClient) GetProductList(ctx context.Context, categoryID string, keyword string, page, pageSize string, sort, status string, ownerID int64) (*pb.GetProductListResponse, error) {
	return c.GetProductListWithHashtags(ctx, categoryID, keyword, page, pageSize, sort, status, ownerID, nil, false)
}

func (c *ProductClient) GetProductListWithHashtags(ctx context.Context, categoryID, keyword, page, pageSize, sort, status string, ownerID int64, hashtags []string, matchAll bool) (*pb.GetProductListResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req := &pb.GetProductListRequest{
		CategoryId:       toCategoryIDList(categoryID),
		Keyword:          keyword,
		Page:             page,
		PageSize:         pageSize,
		Sort:             sort,
		Status:           status,
		OwnerStoreId:     ownerID,
		Hashtags:         hashtags,
		HashtagMatchMode: hashtagMatchMode(matchAll),
	}

	return c.client.GetProductList(ctx, req)
}

func toCategoryIDList(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" || s == "0" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || p == "0" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (c *ProductClient) GetPublicProductList(ctx context.Context, categoryID, keyword, page, pageSize, sort string) (*pb.GetProductListResponse, error) {
	return c.GetPublicProductListWithHashtags(ctx, categoryID, keyword, page, pageSize, sort, nil, false)
}

func (c *ProductClient) GetPublicProductListWithHashtags(ctx context.Context, categoryID, keyword, page, pageSize, sort string, hashtags []string, matchAll bool) (*pb.GetProductListResponse, error) {
	return c.GetPublicProductListFiltered(ctx, PublicProductListFilters{
		CategoryIDs: toCategoryIDList(categoryID),
		Keyword:     keyword,
		Page:        page,
		PageSize:    pageSize,
		Sort:        sort,
		Hashtags:    hashtags,
		MatchAll:    matchAll,
	})
}

type PublicProductListFilters struct {
	CategoryIDs         []string
	Keyword             string
	Page                string
	PageSize            string
	Sort                string
	Hashtags            []string
	MatchAll            bool
	DeliveryTemp        []string
	CertificationTypes  []string
	PriceMin            string
	PriceMax            string
	StoreIDs            []string
	SellerCityCode      string
	FollowedProductOnly bool
	FollowedSellerOnly  bool

	ViewerBuyerID int64
}

func (c *ProductClient) GetPublicProductListFiltered(ctx context.Context, f PublicProductListFilters) (*pb.GetProductListResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req := &pb.GetProductListRequest{
		CategoryId:          f.CategoryIDs,
		Keyword:             f.Keyword,
		Page:                f.Page,
		PageSize:            f.PageSize,
		Sort:                f.Sort,
		Hashtags:            f.Hashtags,
		HashtagMatchMode:    hashtagMatchMode(f.MatchAll),
		OwnerStoreId:        0,
		ViewerBuyerId:       f.ViewerBuyerID,
		DeliveryTempFilter:  f.DeliveryTemp,
		CertificationTypes:  f.CertificationTypes,
		PriceMinFilter:      f.PriceMin,
		PriceMaxFilter:      f.PriceMax,
		StoreIds:            f.StoreIDs,
		SellerCityCode:      f.SellerCityCode,
		FollowedProductOnly: f.FollowedProductOnly,
		FollowedSellerOnly:  f.FollowedSellerOnly,
	}

	return c.client.GetProductList(ctx, req)
}

func (c *ProductClient) GetPublicOriginsSummary(ctx context.Context, categoryID string, limit int32) (*pb.GetPublicOriginsSummaryResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.GetPublicOriginsSummary(ctx, &pb.GetPublicOriginsSummaryRequest{
		CategoryId: categoryID,
		Limit:      limit,
	})
}

func (c *ProductClient) GetPublicSellerCitiesSummary(ctx context.Context) (*pb.GetPublicSellerCitiesSummaryResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return c.client.GetPublicSellerCitiesSummary(ctx, &pb.GetPublicSellerCitiesSummaryRequest{})
}

func (c *ProductClient) SearchHashtags(ctx context.Context, prefix string, mode pb.HashtagSearchMode, limit int32) (*pb.SearchHashtagsResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	return c.client.SearchHashtags(ctx, &pb.SearchHashtagsRequest{
		Prefix: prefix,
		Mode:   mode,
		Limit:  limit,
	})
}

func (c *ProductClient) GetPopularHashtags(ctx context.Context, startFrom, endTo string, limit int32) (*pb.GetPopularHashtagsResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	return c.client.GetPopularHashtags(ctx, &pb.GetPopularHashtagsRequest{
		StartFrom: startFrom,
		EndTo:     endTo,
		Limit:     limit,
	})
}

func hashtagMatchMode(matchAll bool) pb.HashtagMatchMode {
	if matchAll {
		return pb.HashtagMatchMode_HASHTAG_MATCH_ALL
	}
	return pb.HashtagMatchMode_HASHTAG_MATCH_ANY
}

func (c *ProductClient) GetPublicSellerProductList(ctx context.Context, storeID int64, categoryID, keyword, page, pageSize string) (*pb.GetProductListResponse, error) {
	return c.GetPublicSellerProductListWithHashtags(ctx, storeID, categoryID, keyword, page, pageSize, nil, false)
}

func (c *ProductClient) GetPublicSellerProductListWithHashtags(ctx context.Context, storeID int64, categoryID, keyword, page, pageSize string, hashtags []string, matchAll bool) (*pb.GetProductListResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req := &pb.GetProductListRequest{
		StoreId:          strconv.FormatInt(storeID, 10),
		CategoryId:       toCategoryIDList(categoryID),
		Keyword:          keyword,
		Page:             page,
		PageSize:         pageSize,
		Hashtags:         hashtags,
		HashtagMatchMode: hashtagMatchMode(matchAll),
	}

	return c.client.GetProductList(ctx, req)
}

func (c *ProductClient) GetProduct(ctx context.Context, productID string, viewerAccountID int64) (*pb.GetProductResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req := &pb.GetProductRequest{
		ProductId: productID,
		StoreId:   viewerAccountID,
	}

	return c.client.GetProduct(ctx, req)
}

func (c *ProductClient) GetPublicProduct(ctx context.Context, productID string) (*pb.GetProductResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req := &pb.GetPublicProductRequest{
		ProductId: productID,
	}

	return c.client.GetPublicProduct(ctx, req)
}

func (c *ProductClient) GetPublicSellerProducts(ctx context.Context, ownerID int64, categoryID, keyword, page, pageSize string) (*pb.GetProductListResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req := &pb.GetProductListRequest{
		OwnerStoreId: ownerID,
		CategoryId:   toCategoryIDList(categoryID),
		Keyword:      keyword,
		Page:         page,
		PageSize:     pageSize,
	}

	return c.client.GetProductList(ctx, req)
}

func (c *ProductClient) ListSellerProducts(ctx context.Context, ownerID int64, page, pageSize string, status string, categoryID string, keyword string) (*pb.GetProductListResponse, error) {
	return c.GetProductListWithHashtags(ctx, categoryID, keyword, page, pageSize, "", status, ownerID, nil, false)
}

func (c *ProductClient) ListSellerProductsWithHashtags(ctx context.Context, storeID identity.StoreID, page, pageSize, status, categoryID, keyword string, hashtags []string, matchAll bool) (*pb.GetProductListResponse, error) {
	return c.GetProductListWithHashtags(ctx, categoryID, keyword, page, pageSize, "", status, int64(storeID), hashtags, matchAll)
}

func (c *ProductClient) CreateProduct(ctx context.Context, req *pb.CreateProductRequest) (*pb.CreateProductResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	return c.client.CreateProduct(ctx, req)
}

func (c *ProductClient) UpdateProduct(ctx context.Context, req *pb.UpdateProductRequest) (*pb.UpdateProductResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	return c.client.UpdateProduct(ctx, req)
}

func (c *ProductClient) DeleteProduct(ctx context.Context, productID string, storeID identity.StoreID) (*pb.DeleteProductResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	return c.client.DeleteProduct(ctx, &pb.DeleteProductRequest{
		ProductId: productID,
		StoreId:   int64(storeID),
	})
}

func (c *ProductClient) GetProductForAdmin(ctx context.Context, productID string) (*pb.GetProductResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req := &pb.GetProductForAdminRequest{
		ProductId: productID,
	}

	return c.client.GetProductForAdmin(ctx, req)
}

func (c *ProductClient) SearchAdminProducts(ctx context.Context, page, pageSize string, status string, ownerID int64, categoryID string, keyword string) (*pb.GetProductListResponse, error) {
	return c.SearchAdminProductsWithHashtags(ctx, page, pageSize, status, ownerID, categoryID, keyword, nil, false)
}

func (c *ProductClient) SearchAdminProductsWithHashtags(ctx context.Context, page, pageSize, status string, ownerID int64, categoryID, keyword string, hashtags []string, matchAll bool) (*pb.GetProductListResponse, error) {
	return c.GetProductListWithHashtags(ctx, categoryID, keyword, page, pageSize, "", status, ownerID, hashtags, matchAll)
}

func (c *ProductClient) UpdateProductStatus(ctx context.Context, productID, status string) (*pb.UpdateProductResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req := &pb.UpdateProductStatusRequest{
		ProductId: productID,
		Status:    status,
	}

	return c.client.UpdateProductStatus(ctx, req)
}

func (c *ProductClient) UpdateSellerProductStatus(ctx context.Context, productID string, storeID identity.StoreID, status string) (*pb.UpdateProductResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req := &pb.UpdateSellerProductStatusRequest{
		ProductId: productID,
		StoreId:   int64(storeID),
		Status:    status,
	}

	return c.client.UpdateSellerProductStatus(ctx, req)
}

func (c *ProductClient) GetRelatedProducts(ctx context.Context, productID string) (*pb.GetRelatedProductsResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	return c.client.GetRelatedProducts(ctx, &pb.GetRelatedProductsRequest{
		ProductId: productID,
	})
}

func (c *ProductClient) VerifyCertification(ctx context.Context, certNo, certType string) (*pb.VerifyCertificationResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	return c.client.VerifyCertification(ctx, &pb.VerifyCertificationRequest{
		CertNo: certNo,
		Type:   certType,
	})
}

func (c *ProductClient) ListProducts(ctx context.Context, categoryID string, keyword string, page, pageSize string) (*pb.GetProductListResponse, error) {
	return c.GetProductList(ctx, categoryID, keyword, page, pageSize, "", "", 0)
}

func (c *ProductClient) GetProductDetail(ctx context.Context, productID string) (*pb.GetProductResponse, error) {
	return c.GetProduct(ctx, productID, 0)
}

func (c *ProductClient) PurgeProductCache(ctx context.Context, scope, productID string, ownerID int64) (*pb.PurgeProductCacheResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req := &pb.PurgeProductCacheRequest{
		Scope:     scope,
		ProductId: productID,
		StoreId:   ownerID,
	}

	return c.client.PurgeProductCache(ctx, req)
}

func (c *ProductClient) ListProductsByCategoryForAdmin(ctx context.Context, categoryID, page, pageSize string) (*pb.ListProductsByCategoryForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req := &pb.ListProductsByCategoryForAdminRequest{
		CategoryId: categoryID,
		Page:       page,
		PageSize:   pageSize,
	}

	return c.client.ListProductsByCategoryForAdmin(ctx, req)
}

func (c *ProductClient) BatchChangeProductCategoryForAdmin(
	ctx context.Context,
	productIDs []string,
	sourceCategoryID, targetCategoryID string,
	updatedBy int64,
) (*pb.BatchChangeProductCategoryForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	req := &pb.BatchChangeProductCategoryForAdminRequest{
		ProductIds:       productIDs,
		SourceCategoryId: sourceCategoryID,
		TargetCategoryId: targetCategoryID,
		UpdatedBy:        updatedBy,
	}

	return c.client.BatchChangeProductCategoryForAdmin(ctx, req)
}

func (c *ProductClient) SubmitProductCertification(ctx context.Context, req *pb.SubmitProductCertificationRequest) (*pb.ProductCertificationApplicationResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	return c.client.SubmitProductCertification(ctx, req)
}

func (c *ProductClient) ListProductCertificationApplications(ctx context.Context, req *pb.ListProductCertificationApplicationsRequest) (*pb.ListProductCertificationApplicationsResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	return c.client.ListProductCertificationApplications(ctx, req)
}

func (c *ProductClient) WithdrawProductCertification(ctx context.Context, req *pb.WithdrawProductCertificationRequest) (*pb.ProductCertificationApplicationResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	return c.client.WithdrawProductCertification(ctx, req)
}

func (c *ProductClient) ListProductCertificationApplicationsForAdmin(ctx context.Context, req *pb.ListProductCertificationApplicationsForAdminRequest) (*pb.ListProductCertificationApplicationsForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	return c.client.ListProductCertificationApplicationsForAdmin(ctx, req)
}

func (c *ProductClient) GetProductCertificationApplicationForAdmin(ctx context.Context, req *pb.GetProductCertificationApplicationForAdminRequest) (*pb.ProductCertificationApplicationAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	return c.client.GetProductCertificationApplicationForAdmin(ctx, req)
}

func (c *ProductClient) ListProductCertificationAuditLogsForAdmin(ctx context.Context, req *pb.ListProductCertificationAuditLogsForAdminRequest) (*pb.ListProductCertificationAuditLogsForAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	return c.client.ListProductCertificationAuditLogsForAdmin(ctx, req)
}

func (c *ProductClient) ApproveProductCertificationForAdmin(ctx context.Context, req *pb.ReviewProductCertificationForAdminRequest) (*pb.ProductCertificationApplicationAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	return c.client.ApproveProductCertificationForAdmin(ctx, req)
}

func (c *ProductClient) RejectProductCertificationForAdmin(ctx context.Context, req *pb.ReviewProductCertificationForAdminRequest) (*pb.ProductCertificationApplicationAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	return c.client.RejectProductCertificationForAdmin(ctx, req)
}

func (c *ProductClient) RevokeProductCertificationForAdmin(ctx context.Context, req *pb.ReviewProductCertificationForAdminRequest) (*pb.ProductCertificationApplicationAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	return c.client.RevokeProductCertificationForAdmin(ctx, req)
}

func (c *ProductClient) ReverifyProductCertificationForAdmin(ctx context.Context, req *pb.ReverifyProductCertificationForAdminRequest) (*pb.ProductCertificationApplicationAdminResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	return c.client.ReverifyProductCertificationForAdmin(ctx, req)
}
