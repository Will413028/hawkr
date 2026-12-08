package io.github.will413028.hawkr.product.grpc;

import io.github.will413028.hawkr.common.grpc.DelegationCapability;
import io.github.will413028.hawkr.common.grpc.DelegationContext;
import io.github.will413028.hawkr.common.grpc.DelegationContextValidator;
import io.github.will413028.hawkr.common.grpc.DelegationDeniedException;
import io.github.will413028.hawkr.common.grpc.GrpcAuthContext;
import io.github.will413028.hawkr.common.obs.grpc.GrpcErrorHandler;
import io.github.will413028.hawkr.common.grpc.GrpcServiceHelper;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.redis.RedisPatternEvictor;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.common.utils.code.AccountType;
import io.github.will413028.hawkr.common.utils.proto.ProtoConversionUtils;
import io.github.will413028.hawkr.common.utils.code.StockOperationStatus;
import io.github.will413028.hawkr.common.utils.code.ProductStatus;
import io.github.will413028.hawkr.product.domain.ProductPublicationPolicy;
import io.github.will413028.hawkr.product.converter.ProductProtoConverter;
import io.github.will413028.hawkr.product.dto.request.*;
import io.github.will413028.hawkr.product.dto.response.*;
import io.github.will413028.hawkr.product.grpc.client.SellerGrpcClient;
import io.github.will413028.hawkr.seller.grpc.SellerMeta;
import io.github.will413028.hawkr.product.exception.IdempotencyConflictException;
import io.github.will413028.hawkr.product.exception.ProductBusinessException;
import io.github.will413028.hawkr.product.exception.ProductAccessDeniedException;
import io.github.will413028.hawkr.product.exception.ProductNotFoundException;
import io.github.will413028.hawkr.product.exception.ProductPublicNotFoundException;
import io.github.will413028.hawkr.product.entity.ProductEntity;
import io.github.will413028.hawkr.product.entity.ProductSkuEntity;
import io.github.will413028.hawkr.product.entity.projection.SkuCartProjection;
import io.github.will413028.hawkr.product.entity.projection.ProductPublicationBriefProjection;
import io.github.will413028.hawkr.product.repository.ProductSkuRepository;
import com.fasterxml.jackson.core.type.TypeReference;
import com.fasterxml.jackson.databind.ObjectMapper;
import io.github.will413028.hawkr.product.service.ProductService;
import io.github.will413028.hawkr.product.service.CategoryCacheService;
import io.github.will413028.hawkr.product.service.ProductCacheService;
import io.github.will413028.hawkr.product.service.StockService;
import io.github.will413028.hawkr.product.service.GovCertificationService;
import io.github.will413028.hawkr.product.service.ProductCertificationApplicationService;
import io.github.will413028.hawkr.common.utils.code.CertificationType;
import io.github.will413028.hawkr.product.domain.CertificationTypeRules;
import io.grpc.Status;
import io.grpc.StatusRuntimeException;
import io.grpc.stub.StreamObserver;
import net.devh.boot.grpc.server.service.GrpcService;
import org.springframework.dao.DataAccessException;
import org.springframework.data.redis.core.StringRedisTemplate;

import java.util.List;
import java.util.Map;
import java.util.Set;

@GrpcService
public class ProductGrpcService extends ProductServiceGrpc.ProductServiceImplBase {
    private static final ObsLogger log = ObsLogger.forClass(ProductGrpcService.class);
    private static final String SKU_IDS_REQUIRED_MESSAGE = "sku_ids 不可為空";

    private static final int BATCH_MAX_ITEMS = 50;
    private static final ObjectMapper SHIPPING_METHOD_MAPPER = new ObjectMapper();
    private static final TypeReference<List<ProductSkuEntity.ShippingMethodItem>> SHIPPING_METHOD_TYPE_REF = new TypeReference<>() {};

    private final ProductService productService;
    private final ProductProtoConverter protoConverter;
    private final ProductCacheService cacheService;
    private final CategoryCacheService categoryCacheService;
    private final StringRedisTemplate redisTemplate;
    private final StockService stockService;
    private final SellerGrpcClient sellerGrpcClient;
    private final ProductSkuRepository skuRepository;
    private final GovCertificationService govCertificationService;
    private final io.github.will413028.hawkr.product.service.HashtagService hashtagService;
    private final io.github.will413028.hawkr.product.service.PopularHashtagService popularHashtagService;
    private final io.github.will413028.hawkr.product.repository.ProductRepository productRepository;
    private final io.github.will413028.hawkr.product.service.ProductCertificationApplicationService certificationApplicationService;
    private final io.github.will413028.hawkr.product.converter.ProductCertificationApplicationConverter certificationConverter;

    public ProductGrpcService(
            ProductService productService,
            ProductProtoConverter protoConverter,
            ProductCacheService cacheService,
            CategoryCacheService categoryCacheService,
            StringRedisTemplate redisTemplate,
            StockService stockService,
            SellerGrpcClient sellerGrpcClient,
            ProductSkuRepository skuRepository,
            GovCertificationService govCertificationService,
            io.github.will413028.hawkr.product.service.HashtagService hashtagService,
            io.github.will413028.hawkr.product.service.PopularHashtagService popularHashtagService,
            io.github.will413028.hawkr.product.repository.ProductRepository productRepository,
            io.github.will413028.hawkr.product.service.ProductCertificationApplicationService certificationApplicationService,
            io.github.will413028.hawkr.product.converter.ProductCertificationApplicationConverter certificationConverter
    ) {
        this.productService = productService;
        this.protoConverter = protoConverter;
        this.cacheService = cacheService;
        this.categoryCacheService = categoryCacheService;
        this.redisTemplate = redisTemplate;
        this.stockService = stockService;
        this.sellerGrpcClient = sellerGrpcClient;
        this.skuRepository = skuRepository;
        this.govCertificationService = govCertificationService;
        this.hashtagService = hashtagService;
        this.popularHashtagService = popularHashtagService;
        this.productRepository = productRepository;
        this.certificationApplicationService = certificationApplicationService;
        this.certificationConverter = certificationConverter;
    }

    @Override
    public void createProduct(CreateProductRequest request, StreamObserver<CreateProductResponse> responseObserver) {
        try {
            GrpcAuthContext.requireSellerOrDelegated(delegationOrNull(request.hasDelegation(), request.getDelegation()),
                    request.getStoreId(), DelegationCapability.PRODUCTS_WRITE, request.getIdempotencyKey());

            if (request.getIdempotencyKey().isEmpty()) {
                responseObserver.onNext(CreateProductResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("idempotency_key 為必填欄位")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            if (request.getName().isEmpty()) {
                responseObserver.onNext(CreateProductResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("商品名稱為必填欄位")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            if (request.getSkusCount() == 0) {
                responseObserver.onNext(CreateProductResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("至少需要一個商品規格 (SKU)")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            CreateProductDTO dto = protoConverter.toCreateDTO(request);

            ProductWriteOutcome outcome = productService.createProductWithWarnings(dto);
            ProductDetailDTO result = outcome.detail();

            ProductDetail productDetail = protoConverter.toProductDetailProto(result);

            CreateProductResponse.Builder responseBuilder = CreateProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("商品建立成功")
                    .setData(productDetail);
            addCertificationWarnings(outcome, responseBuilder::addCertificationWarnings);
            responseObserver.onNext(responseBuilder.build());

            log.info("ProductGrpcService.createProduct.success", "商品建立成功，name=" + result.getName(), "product_id", result.getId());

        } catch (DelegationDeniedException e) {
            log.warn("ProductGrpcService.createProduct.delegationDenied", "代行判定失敗 code=" + e.code());
            responseObserver.onNext(CreateProductResponse.newBuilder()
                    .setCode(e.code())
                    .setMessage(e.getMessage())
                    .build());
        } catch (IdempotencyConflictException e) {
            log.warn("ProductGrpcService.createProduct.conflict", "冪等衝突: " + e.getMessage(), "key", request.getIdempotencyKey());
            responseObserver.onNext(CreateProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.CONFLICT.code())
                    .setMessage(e.getMessage())
                    .build());
        } catch (ProductBusinessException e) {
            int code = e.code();
            String msg = e.getMessage();
            if (e.responseCode() == GrpcResponseCode.INTERNAL_ERROR) {
                code = GrpcResponseCode.SERVICE_UNAVAILABLE.code();
                msg = "圖片處理失敗: " + msg;
                log.error("ProductGrpcService.createProduct.mediaFailed", "Media Service 呼叫失敗: " + e.getMessage());
            } else {
                log.warn("ProductGrpcService.createProduct.businessFailed", "code=" + code + ", msg=" + msg);
            }
            responseObserver.onNext(CreateProductResponse.newBuilder()
                    .setCode(code)
                    .setMessage(msg)
                    .build());
        } catch (IllegalArgumentException e) {
            log.warn("ProductGrpcService.createProduct.invalidParam", "參數錯誤: " + e.getMessage());
            responseObserver.onNext(CreateProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.INVALID_PARAM.code())
                    .setMessage(e.getMessage())
                    .build());
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(CreateProductResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, CreateProductResponse.newBuilder(), e, "ProductGrpcService", "createProduct");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void updateProduct(UpdateProductRequest request, StreamObserver<UpdateProductResponse> responseObserver) {
        try {
            GrpcAuthContext.requireSellerOrDelegated(delegationOrNull(request.hasDelegation(), request.getDelegation()),
                    request.getStoreId(), DelegationCapability.PRODUCTS_WRITE, request.getIdempotencyKey());

            if (request.getIdempotencyKey().isEmpty()) {
                responseObserver.onNext(UpdateProductResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("idempotency_key 為必填欄位")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            if (request.getProductId().isEmpty()) {
                responseObserver.onNext(UpdateProductResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("product_id 為必填欄位")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            UpdateProductDTO dto = protoConverter.toUpdateDTO(request);

            ProductWriteOutcome outcome = productService.updateProductWithWarnings(dto);
            ProductDetailDTO result = outcome.detail();

            ProductDetail productDetail = protoConverter.toProductDetailProto(result);

            UpdateProductResponse.Builder responseBuilder = UpdateProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("商品更新成功")
                    .setData(productDetail);
            addCertificationWarnings(outcome, responseBuilder::addCertificationWarnings);
            responseObserver.onNext(responseBuilder.build());

            log.info("ProductGrpcService.updateProduct.success", "商品更新成功", "product_id", result.getId());

        } catch (DelegationDeniedException e) {
            log.warn("ProductGrpcService.updateProduct.delegationDenied", "代行判定失敗 code=" + e.code());
            responseObserver.onNext(UpdateProductResponse.newBuilder()
                    .setCode(e.code())
                    .setMessage(e.getMessage())
                    .build());
        } catch (ProductNotFoundException e) {
            log.warn("ProductGrpcService.updateProduct.notFound", "商品不存在", "product_id", request.getProductId());
            responseObserver.onNext(UpdateProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.NOT_FOUND.code())
                    .setMessage("商品不存在")
                    .build());
        } catch (IdempotencyConflictException e) {
            log.warn("ProductGrpcService.updateProduct.conflict", "冪等衝突: " + e.getMessage(), "key", request.getIdempotencyKey());
            responseObserver.onNext(UpdateProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.CONFLICT.code())
                    .setMessage(e.getMessage())
                    .build());
        } catch (ProductBusinessException e) {
            log.warn("ProductGrpcService.updateProduct.businessException",
                    "業務例外 code=" + e.code() + " msg=" + e.getMessage());
            responseObserver.onNext(UpdateProductResponse.newBuilder()
                    .setCode(e.code())
                    .setMessage(e.getMessage())
                    .build());
        } catch (IllegalArgumentException e) {
            log.warn("ProductGrpcService.updateProduct.invalidParam", "參數錯誤: " + e.getMessage());
            responseObserver.onNext(UpdateProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.INVALID_PARAM.code())
                    .setMessage(e.getMessage())
                    .build());
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(UpdateProductResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, UpdateProductResponse.newBuilder(), e, "ProductGrpcService", "updateProduct");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void getProduct(GetProductRequest request, StreamObserver<GetProductResponse> responseObserver) {
        try {
            if (request.getProductId().isEmpty()) {
                responseObserver.onNext(GetProductResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("product_id 為必填欄位")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            long storeId = request.getStoreId();

            DelegationContext delegation = delegationOrNull(request.hasDelegation(), request.getDelegation());
            if (delegation != null) {
                GrpcAuthContext.requireSellerOrDelegated(delegation, storeId, DelegationCapability.PRODUCTS_READ);
            }

            ProductDetailDTO result = delegation != null
                    ? productService.getProduct(request.getProductId(), storeId, true)
                    : productService.getProduct(request.getProductId(), storeId);

            ProductDetail productDetail = protoConverter.toProductDetailProto(result);

            boolean selfOwned = storeId > 0 && Long.valueOf(storeId).equals(result.getStoreId());
            productDetail = productDetail.toBuilder().setSelfOwned(selfOwned).build();

            responseObserver.onNext(GetProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("查詢成功")
                    .setData(productDetail)
                    .build());

            log.info("ProductGrpcService.getProduct.success", "查詢商品成功", "product_id", request.getProductId());

        } catch (ProductNotFoundException e) {
            log.warn("ProductGrpcService.getProduct.notFound", "商品不存在", "product_id", request.getProductId());
            responseObserver.onNext(GetProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.NOT_FOUND.code())
                    .setMessage("商品不存在")
                    .build());
        } catch (DelegationDeniedException e) {
            log.warn("ProductGrpcService.getProduct.delegationDenied", "代行判定失敗 code=" + e.code());
            responseObserver.onNext(GetProductResponse.newBuilder()
                    .setCode(e.code())
                    .setMessage(e.getMessage())
                    .build());
        } catch (ProductAccessDeniedException e) {
            log.warn("ProductGrpcService.getProduct.accessDenied", "無權存取商品: " + e.getMessage());
            responseObserver.onNext(GetProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.NOT_FOUND.code())
                    .setMessage("商品不存在")
                    .build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetProductResponse.newBuilder(), e, "ProductGrpcService", "getProduct");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void getPublicProduct(GetPublicProductRequest request, StreamObserver<GetProductResponse> responseObserver) {
        try {
            if (request.getProductId().isEmpty()) {
                responseObserver.onNext(GetProductResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("product_id 為必填欄位")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            ProductDetailDTO result = productService.getPublicProduct(request.getProductId());

            ProductDetail productDetail = protoConverter.toProductDetailProto(result);

            responseObserver.onNext(GetProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("查詢成功")
                    .setData(productDetail)
                    .build());

            log.info("ProductGrpcService.getPublicProduct.success", "公開查詢商品成功", "product_id", request.getProductId());

        } catch (ProductPublicNotFoundException e) {
            responseObserver.onNext(GetProductResponse.newBuilder()
                    .setCode(e.responseCode().code())
                    .setMessage(e.responseCode().message())
                    .build());
        } catch (ProductNotFoundException e) {
            responseObserver.onNext(GetProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.NOT_FOUND.code())
                    .setMessage("商品不存在")
                    .build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetProductResponse.newBuilder(), e, "ProductGrpcService", "getPublicProduct");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void getProductList(GetProductListRequest request, StreamObserver<GetProductListResponse> responseObserver) {
        try {
            DelegationContext delegation = delegationOrNull(request.hasDelegation(), request.getDelegation());
            if (delegation != null) {
                GrpcAuthContext.requireSellerOrDelegated(delegation, request.getOwnerStoreId(),
                        DelegationCapability.PRODUCTS_READ);
            }

            ProductQueryDTO query = protoConverter.toQueryDTO(request);

            boolean isPublic = request.getOwnerStoreId() <= 0;
            if (isPublic) {
                query.setStatus(ProductStatus.ACTIVE.value());
                query.setPublicApi(true);
            }

            ProductListResultDTO result = productService.getProductList(query);

            GetProductListResponse.Builder responseBuilder = GetProductListResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("查詢成功")
                    .setTotal(String.valueOf(result.getTotal()))
                    .setPage(String.valueOf(result.getPage()))
                    .setPageSize(String.valueOf(result.getPageSize()));

            for (ProductListItemDTO item : result.getProducts()) {
                ProductListItem protoItem = protoConverter.toProductListItemProto(item);
                responseBuilder.addProducts(protoItem);
            }

            responseObserver.onNext(responseBuilder.build());

            log.info("ProductGrpcService.getProductList.success", "查詢商品列表成功，total=" + result.getTotal() + "，page=" + result.getPage());

        } catch (DelegationDeniedException e) {
            log.warn("ProductGrpcService.getProductList.delegationDenied", "代行判定失敗 code=" + e.code());
            responseObserver.onNext(GetProductListResponse.newBuilder()
                    .setCode(e.code())
                    .setMessage(e.getMessage())
                    .build());
        } catch (io.github.will413028.hawkr.product.grpc.client.BuyerGrpcClient.BuyerServiceUnavailableException e) {
            log.warn("ProductGrpcService.getProductList.buyerUnavailable",
                    "buyer service 不可用，followed filter 失敗: " + e.getMessage());
            GetProductListResponse resp = GetProductListResponse.newBuilder()
                    .setCode(GrpcResponseCode.SERVICE_UNAVAILABLE.code())
                    .setMessage("buyer service unavailable")
                    .build();
            responseObserver.onNext(resp);
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetProductListResponse.newBuilder(), e, "ProductGrpcService", "getProductList");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void getProductForAdmin(GetProductForAdminRequest request,
            StreamObserver<GetProductResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.ADMIN);

            if (request.getProductId().isEmpty()) {
                responseObserver.onNext(GetProductResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("product_id 為必填欄位")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            ProductDetailDTO result = productService.getProductForAdmin(request.getProductId());

            ProductDetail productDetail = protoConverter.toProductDetailProto(result);

            responseObserver.onNext(GetProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("查詢成功")
                    .setData(productDetail)
                    .build());

            log.info("ProductGrpcService.getProductForAdmin.success", "管理員查詢商品成功", "product_id", request.getProductId());

        } catch (ProductNotFoundException e) {
            log.warn("ProductGrpcService.getProductForAdmin.notFound", "商品不存在", "product_id", request.getProductId());
            responseObserver.onNext(GetProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.NOT_FOUND.code())
                    .setMessage("商品不存在")
                    .build());
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(GetProductResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetProductResponse.newBuilder(), e, "ProductGrpcService", "getProductForAdmin");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void updateProductStatus(UpdateProductStatusRequest request,
            StreamObserver<UpdateProductResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.ADMIN);

            if (request.getProductId().isEmpty()) {
                responseObserver.onNext(UpdateProductResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("product_id 為必填欄位")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            if (request.getStatus().isEmpty()) {
                responseObserver.onNext(UpdateProductResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("status 為必填欄位")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            ProductDetailDTO result = productService.updateProductStatus(
                    request.getProductId(), request.getStatus());

            ProductDetail productDetail = protoConverter.toProductDetailProto(result);

            responseObserver.onNext(UpdateProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("商品狀態更新成功")
                    .setData(productDetail)
                    .build());

            log.info("ProductGrpcService.updateProductStatus.success", "管理員更新商品狀態成功", "product_id", request.getProductId());

        } catch (ProductNotFoundException e) {
            log.warn("ProductGrpcService.updateProductStatus.notFound", "商品不存在", "product_id", request.getProductId());
            responseObserver.onNext(UpdateProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.NOT_FOUND.code())
                    .setMessage("商品不存在")
                    .build());
        } catch (IllegalArgumentException e) {
            log.warn("ProductGrpcService.updateProductStatus.invalidParam", "參數錯誤: " + e.getMessage());
            responseObserver.onNext(UpdateProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.INVALID_PARAM.code())
                    .setMessage(e.getMessage())
                    .build());
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(UpdateProductResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, UpdateProductResponse.newBuilder(), e, "ProductGrpcService", "updateProductStatus");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void updateSellerProductStatus(UpdateSellerProductStatusRequest request,
            StreamObserver<UpdateProductResponse> responseObserver) {
        try {
            GrpcAuthContext.requireSellerOrDelegated(delegationOrNull(request.hasDelegation(), request.getDelegation()),
                    request.getStoreId(), DelegationCapability.PRODUCTS_PUBLISH, request.getIdempotencyKey());

            if (request.getProductId().isEmpty()) {
                responseObserver.onNext(UpdateProductResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("product_id 為必填欄位")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            if (request.getStatus().isEmpty()) {
                responseObserver.onNext(UpdateProductResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("status 為必填欄位")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            ProductDetailDTO result = productService.updateSellerProductStatus(
                    request.getProductId(), request.getStoreId(), request.getStatus(),
                    request.getExpectedVersion());

            ProductDetail productDetail = protoConverter.toProductDetailProto(result);

            responseObserver.onNext(UpdateProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("商品狀態更新成功")
                    .setData(productDetail)
                    .build());

            log.info("ProductGrpcService.updateSellerProductStatus.success",
                    "賣家更新商品狀態成功，product_id=" + request.getProductId()
                            + "，store_id=" + request.getStoreId());

        } catch (DelegationDeniedException e) {
            log.warn("ProductGrpcService.updateSellerProductStatus.delegationDenied",
                    "代行判定失敗 code=" + e.code());
            responseObserver.onNext(UpdateProductResponse.newBuilder()
                    .setCode(e.code())
                    .setMessage(e.getMessage())
                    .build());
        } catch (ProductNotFoundException e) {
            log.warn("ProductGrpcService.updateSellerProductStatus.notFound",
                    "商品不存在", "product_id", request.getProductId());
            responseObserver.onNext(UpdateProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.NOT_FOUND.code())
                    .setMessage("商品不存在")
                    .build());
        } catch (IllegalArgumentException e) {
            log.warn("ProductGrpcService.updateSellerProductStatus.invalidParam",
                    "參數錯誤: " + e.getMessage());
            responseObserver.onNext(UpdateProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.INVALID_PARAM.code())
                    .setMessage(e.getMessage())
                    .build());
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(UpdateProductResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, UpdateProductResponse.newBuilder(), e,
                    "ProductGrpcService", "updateSellerProductStatus");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void batchGetSellerProductsForDelegation(BatchGetSellerProductsForDelegationRequest request,
            StreamObserver<BatchGetSellerProductsForDelegationResponse> responseObserver) {
        try {
            GrpcAuthContext.requireSellerOrDelegated(delegationOrNull(request.hasDelegation(), request.getDelegation()),
                    request.getStoreId(), DelegationCapability.PRODUCTS_READ);

            String shapeError = validateBatchProductIds(request.getProductIdsList());
            if (shapeError != null) {
                responseObserver.onNext(BatchGetSellerProductsForDelegationResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage(shapeError)
                        .build());
                responseObserver.onCompleted();
                return;
            }

            BatchGetSellerProductsForDelegationResponse.Builder builder =
                    BatchGetSellerProductsForDelegationResponse.newBuilder()
                            .setCode(GrpcResponseCode.SUCCESS.code())
                            .setMessage("查詢成功");
            for (ProductSnapshotDTO snapshot : productService.getProductSnapshotsForDelegation(
                    request.getStoreId(), request.getProductIdsList(), true)) {
                BatchProductSnapshot.Builder item = BatchProductSnapshot.newBuilder()
                        .setProductId(snapshot.getProductId())
                        .setFound(snapshot.isFound())
                        .setVersion(snapshot.getVersion() != null ? String.valueOf(snapshot.getVersion()) : "0")
                        .setStatus(snapshot.getStatus() != null ? snapshot.getStatus() : "")
                        .setName(snapshot.getName() != null ? snapshot.getName() : "");
                if (snapshot.getDetail() != null) {
                    item.setDetail(protoConverter.toProductDetailProto(snapshot.getDetail()));
                }
                builder.addResults(item.build());
            }
            responseObserver.onNext(builder.build());

            log.info("ProductGrpcService.batchGetSellerProductsForDelegation.success",
                    "批次快照查詢成功，count=" + request.getProductIdsCount()
                            + "，store_id=" + request.getStoreId());
        } catch (DelegationDeniedException e) {
            log.warn("ProductGrpcService.batchGetSellerProductsForDelegation.delegationDenied",
                    "代行判定失敗 code=" + e.code());
            responseObserver.onNext(BatchGetSellerProductsForDelegationResponse.newBuilder()
                    .setCode(e.code())
                    .setMessage(e.getMessage())
                    .build());
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(BatchGetSellerProductsForDelegationResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    BatchGetSellerProductsForDelegationResponse.newBuilder(), e,
                    "ProductGrpcService", "batchGetSellerProductsForDelegation");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void batchUpdateSellerProductStatus(BatchUpdateSellerProductStatusRequest request,
            StreamObserver<BatchUpdateSellerProductStatusResponse> responseObserver) {
        try {
            DelegationContext delegation = delegationOrNull(request.hasDelegation(), request.getDelegation());
            DelegationContextValidator.validateBatch(delegation, request.getStoreId(),
                    DelegationCapability.PRODUCTS_PUBLISH, request.getIdempotencyKey(),
                    request.getItemsList().stream().map(BatchProductStatusItem::getAuditLogId).toList());
            if (delegation == null) {
                GrpcAuthContext.requireAccountType(AccountType.SELLER);
            }

            String shapeError = validateBatchProductIds(
                    request.getItemsList().stream().map(BatchProductStatusItem::getProductId).toList());
            if (shapeError == null && request.getStatus().isEmpty()) {
                shapeError = "status 為必填欄位";
            }
            if (shapeError != null) {
                responseObserver.onNext(BatchUpdateSellerProductStatusResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage(shapeError)
                        .build());
                responseObserver.onCompleted();
                return;
            }

            int succeeded = 0;
            BatchUpdateSellerProductStatusResponse.Builder builder =
                    BatchUpdateSellerProductStatusResponse.newBuilder()
                            .setCode(GrpcResponseCode.SUCCESS.code())
                            .setMessage(GrpcResponseCode.SUCCESS.message());
            for (BatchProductStatusItem item : request.getItemsList()) {
                BatchProductStatusResult result = applyBatchStatusItem(request, item);
                if (result.getOk()) {
                    succeeded++;
                }
                builder.addResults(result);
            }
            int requested = request.getItemsCount();
            responseObserver.onNext(builder
                    .setRequested(String.valueOf(requested))
                    .setSucceeded(String.valueOf(succeeded))
                    .setFailed(String.valueOf(requested - succeeded))
                    .build());

            log.info("ProductGrpcService.batchUpdateSellerProductStatus.success",
                    "批次狀態更新完成，requested=" + requested + "，succeeded=" + succeeded
                            + "，store_id=" + request.getStoreId());
        } catch (DelegationDeniedException e) {
            log.warn("ProductGrpcService.batchUpdateSellerProductStatus.delegationDenied",
                    "代行判定失敗 code=" + e.code());
            responseObserver.onNext(BatchUpdateSellerProductStatusResponse.newBuilder()
                    .setCode(e.code())
                    .setMessage(e.getMessage())
                    .build());
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(BatchUpdateSellerProductStatusResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    BatchUpdateSellerProductStatusResponse.newBuilder(), e,
                    "ProductGrpcService", "batchUpdateSellerProductStatus");
            return;
        }
        responseObserver.onCompleted();
    }

    private BatchProductStatusResult applyBatchStatusItem(BatchUpdateSellerProductStatusRequest request,
            BatchProductStatusItem item) {
        BatchProductStatusResult.Builder result = BatchProductStatusResult.newBuilder()
                .setProductId(item.getProductId())
                .setAuditLogId(item.getAuditLogId());
        try {
            ProductDetailDTO updated = productService.updateSellerProductStatus(
                    item.getProductId(), request.getStoreId(), request.getStatus(), item.getExpectedVersion());
            return result.setOk(true)
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setVersion(updated.getVersion() != null ? String.valueOf(updated.getVersion()) : "0")
                    .build();
        } catch (Exception e) {
            int code;
            if (e instanceof DelegationDeniedException dde) {
                code = dde.code();
            } else if (e instanceof ProductNotFoundException) {
                code = GrpcResponseCode.NOT_FOUND.code();
            } else if (e instanceof ProductBusinessException pbe) {
                code = pbe.code();
            } else if (e instanceof IllegalArgumentException) {
                code = GrpcResponseCode.INVALID_PARAM.code();
            } else {
                code = GrpcResponseCode.INTERNAL_ERROR.code();
                log.error("ProductGrpcService.batchUpdateSellerProductStatus.itemFailed",
                        "批次項目失敗，product_id=" + item.getProductId(), e);
            }
            return result.setOk(false)
                    .setCode(code)
                    .setMessage(e.getMessage() != null ? e.getMessage() : "")
                    .setVersion(currentVersionOf(request.getStoreId(), item.getProductId()))
                    .build();
        }
    }

    private String currentVersionOf(long storeId, String productId) {
        try {
            List<ProductSnapshotDTO> snapshots =
                    productService.getProductSnapshotsForDelegation(storeId, List.of(productId));
            ProductSnapshotDTO snapshot = snapshots.isEmpty() ? null : snapshots.get(0);
            return snapshot != null && snapshot.getVersion() != null
                    ? String.valueOf(snapshot.getVersion()) : "0";
        } catch (Exception e) {
            return "0";
        }
    }

    private String validateBatchProductIds(List<String> productIds) {
        if (productIds.isEmpty()) {
            return "至少需要一筆商品";
        }
        if (productIds.size() > BATCH_MAX_ITEMS) {
            return "單次批次上限 " + BATCH_MAX_ITEMS + " 筆";
        }
        Set<String> seen = new java.util.HashSet<>();
        for (String productId : productIds) {
            if (productId.isEmpty()) {
                return "product_id 為必填欄位";
            }
            if (!seen.add(productId)) {
                return "product_id 不可重複: " + productId;
            }
        }
        return null;
    }

    private static DelegationContext delegationOrNull(boolean present, DelegationContext delegation) {
        return present ? delegation : null;
    }

    @Override
    public void purgeProductCache(PurgeProductCacheRequest request, StreamObserver<PurgeProductCacheResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.ADMIN);

            String scope = request.getScope();

            if (scope == null || scope.isEmpty()) {
                responseObserver.onNext(PurgeProductCacheResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("scope 為必填欄位（all/detail/list）")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            int purgedKeys = 0;
            String description;

            switch (scope.toLowerCase()) {
                case "all" -> {
                    purgedKeys += safePurgeByPattern("prod:detail:*");
                    purgedKeys += safePurgeByPattern("prod:list:*");

                    categoryCacheService.evict();
                    purgedKeys++;

                    description = "已清除所有商品快取（詳情 + 列表 + 分類）";
                    log.info("ProductGrpcService.purgeProductCache.success", "清除所有快取成功", "purged_keys", String.valueOf(purgedKeys));
                }
                case "detail" -> {
                    String productId = request.getProductId();
                    if (productId == null || productId.isEmpty()) {
                        responseObserver.onNext(PurgeProductCacheResponse.newBuilder()
                                .setCode(GrpcResponseCode.INVALID_PARAM.code())
                                .setMessage("當 scope=detail 時，product_id 為必填欄位")
                                .build());
                        responseObserver.onCompleted();
                        return;
                    }

                    cacheService.evictProductDetail(productId);
                    purgedKeys = 1;
                    description = "已清除商品詳情快取：" + productId;
                    log.info("ProductGrpcService.purgeProductCache.success", "清除商品詳情快取成功", "product_id", productId);
                }
                case "list" -> {
                    Long storeId = request.getStoreId();
                    if (storeId > 0) {
                        purgedKeys = safePurgeByPattern("prod:list:" + storeId + ":*");
                        description = "已清除賣家 " + storeId + " 的列表快取";
                        log.info("ProductGrpcService.purgeProductCache.success", "清除列表快取成功", "store_id", String.valueOf(storeId));
                    } else {
                        cacheService.evictAllProductLists();
                        purgedKeys = safePurgeByPattern("prod:list:*");
                        description = "已清除所有商品列表快取";
                        log.info("ProductGrpcService.purgeProductCache.success", "清除所有列表快取成功");
                    }
                }
                case "category" -> {
                    categoryCacheService.evict();
                    purgedKeys = 1;
                    description = "已清除分類快取";
                    log.info("ProductGrpcService.purgeProductCache.success", "清除分類快取成功");
                }
                default -> {
                    responseObserver.onNext(PurgeProductCacheResponse.newBuilder()
                            .setCode(GrpcResponseCode.INVALID_PARAM.code())
                            .setMessage("無效的 scope 值，必須為 all/detail/list/category")
                            .build());
                    responseObserver.onCompleted();
                    return;
                }
            }

            PurgeCacheResult result = PurgeCacheResult.newBuilder()
                    .setScope(scope)
                    .setPurgedKeys(String.valueOf(purgedKeys))
                    .setDescription(description)
                    .build();

            responseObserver.onNext(PurgeProductCacheResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("快取清除成功")
                    .setData(result)
                    .build());

        } catch (StatusRuntimeException e) {
            responseObserver.onNext(PurgeProductCacheResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, PurgeProductCacheResponse.newBuilder(), e, "ProductGrpcService", "purgeProductCache");
            return;
        }
        responseObserver.onCompleted();
    }

    private int safePurgeByPattern(String pattern) {
        try {
            return (int) RedisPatternEvictor.scanUnlink(redisTemplate, pattern);
        } catch (DataAccessException e) {
            log.warn("ProductGrpcService.purgeProductCache.unavailable", "Redis 失聯，清除快取略過: " + e.getMessage(), "pattern", pattern);
            return 0;
        }
    }

    @Override
    public void deductStock(DeductStockRequest request, StreamObserver<StockOperationResponse> responseObserver) {
        try {
            if (request.getStockTxId().isEmpty()) {
                responseObserver.onNext(StockOperationResponse.newBuilder()
                        .setStatus(StockOperationStatus.SYSTEM_ERROR.value())
                        .setMessage("stock_tx_id 為必填欄位")
                        .build());
                responseObserver.onCompleted();
                return;
            }
            if (request.getItemsList().isEmpty()) {
                responseObserver.onNext(StockOperationResponse.newBuilder()
                        .setStatus(StockOperationStatus.SYSTEM_ERROR.value())
                        .setMessage("items 不可為空")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            List<StockService.StockItemParam> items = request.getItemsList().stream()
                    .map(item -> new StockService.StockItemParam(
                            parseLong(item.getSkuId()),
                            parseInt(item.getQuantity())))
                    .toList();

            StockService.StockResult result = stockService.deductStock(request.getStockTxId(), items);

            responseObserver.onNext(StockOperationResponse.newBuilder()
                    .setStatus(mapStockStatus(result))
                    .setMessage(result == StockService.StockResult.SUCCESS ? "庫存扣減成功" : "重複請求，已忽略")
                    .build());

            log.info("ProductGrpcService.deductStock.success", "庫存扣減完成",
                    "stockTxId", request.getStockTxId());

        } catch (StockService.InsufficientStockException e) {
            log.warn("ProductGrpcService.deductStock.insufficient", e.getMessage(),
                    "skuId", String.valueOf(e.getSkuId()));

            int availableQty = 0;
            try {
                var skuOpt = skuRepository.findById(e.getSkuId());
                if (skuOpt.isPresent()) {
                    availableQty = skuOpt.get().getStockQty() != null ? skuOpt.get().getStockQty() : 0;
                }
            } catch (Exception ex) {
                log.warn("ProductGrpcService.deductStock.queryStockFailed",
                        "查詢剩餘庫存失敗: " + ex.getMessage());
            }

            responseObserver.onNext(StockOperationResponse.newBuilder()
                    .setStatus(StockOperationStatus.INSUFFICIENT_STOCK.value())
                    .setMessage(e.getMessage())
                    .addInsufficientItems(InsufficientItem.newBuilder()
                            .setSkuId(String.valueOf(e.getSkuId()))
                            .setRequestedQty(String.valueOf(e.getRequestedQuantity()))
                            .setAvailableQty(String.valueOf(availableQty))
                            .build())
                    .build());
        } catch (IllegalArgumentException e) {
            log.warn("ProductGrpcService.deductStock.invalidParam", "參數格式錯誤: " + e.getMessage());
            responseObserver.onNext(StockOperationResponse.newBuilder()
                    .setStatus(StockOperationStatus.SYSTEM_ERROR.value())
                    .setMessage("參數格式錯誤: " + e.getMessage())
                    .build());
        } catch (Exception e) {
            log.error("ProductGrpcService.deductStock.failed", "庫存扣減失敗", e);
            responseObserver.onNext(StockOperationResponse.newBuilder()
                    .setStatus(StockOperationStatus.SYSTEM_ERROR.value())
                    .setMessage(GrpcResponseCode.INTERNAL_ERROR.message())
                    .build());
        }
        responseObserver.onCompleted();
    }

    @Override
    public void restoreStock(RestoreStockRequest request, StreamObserver<StockOperationResponse> responseObserver) {
        try {
            if (request.getStockTxId().isEmpty()) {
                responseObserver.onNext(StockOperationResponse.newBuilder()
                        .setStatus(StockOperationStatus.SYSTEM_ERROR.value())
                        .setMessage("stock_tx_id 為必填欄位")
                        .build());
                responseObserver.onCompleted();
                return;
            }
            if (request.getItemsList().isEmpty()) {
                responseObserver.onNext(StockOperationResponse.newBuilder()
                        .setStatus(StockOperationStatus.SYSTEM_ERROR.value())
                        .setMessage("items 不可為空")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            List<StockService.StockItemParam> items = request.getItemsList().stream()
                    .map(item -> new StockService.StockItemParam(
                            parseLong(item.getSkuId()),
                            parseInt(item.getQuantity())))
                    .toList();

            StockService.StockResult result = stockService.restoreStock(request.getStockTxId(), items);

            responseObserver.onNext(StockOperationResponse.newBuilder()
                    .setStatus(mapStockStatus(result))
                    .setMessage(result == StockService.StockResult.SUCCESS ? "庫存歸還成功" : "重複請求，已忽略")
                    .build());

            log.info("ProductGrpcService.restoreStock.success", "庫存歸還完成",
                    "stockTxId", request.getStockTxId());

        } catch (IllegalArgumentException e) {
            log.warn("ProductGrpcService.restoreStock.invalidParam", "參數格式錯誤: " + e.getMessage());
            responseObserver.onNext(StockOperationResponse.newBuilder()
                    .setStatus(StockOperationStatus.SYSTEM_ERROR.value())
                    .setMessage("參數格式錯誤: " + e.getMessage())
                    .build());
        } catch (Exception e) {
            log.error("ProductGrpcService.restoreStock.failed", "庫存歸還失敗", e);
            responseObserver.onNext(StockOperationResponse.newBuilder()
                    .setStatus(StockOperationStatus.SYSTEM_ERROR.value())
                    .setMessage(GrpcResponseCode.INTERNAL_ERROR.message())
                    .build());
        }
        responseObserver.onCompleted();
    }

    @Override
    public void getStock(GetStockRequest request, StreamObserver<GetStockResponse> responseObserver) {
        try {
            if (request.getSkuIdsList().isEmpty()) {
                responseObserver.onNext(GetStockResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage(SKU_IDS_REQUIRED_MESSAGE)
                        .build());
                responseObserver.onCompleted();
                return;
            }

            List<Long> skuIds = request.getSkuIdsList().stream()
                    .map(this::parseLong)
                    .toList();

            Map<Long, Integer> stockMap = stockService.getStock(skuIds);

            GetStockResponse.Builder responseBuilder = GetStockResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("查詢成功");

            for (Map.Entry<Long, Integer> entry : stockMap.entrySet()) {
                responseBuilder.addItems(StockInfo.newBuilder()
                        .setSkuId(formatLongOrZero(entry.getKey()))
                        .setStockQty(formatInt(entry.getValue()))
                        .build());
            }

            responseObserver.onNext(responseBuilder.build());

            log.info("ProductGrpcService.getStock.success", "庫存查詢成功",
                    "count", String.valueOf(stockMap.size()));

        } catch (IllegalArgumentException e) {
            log.warn("ProductGrpcService.getStock.invalidParam", "參數格式錯誤: " + e.getMessage());
            responseObserver.onNext(GetStockResponse.newBuilder()
                    .setCode(GrpcResponseCode.INVALID_PARAM.code())
                    .setMessage("參數格式錯誤: " + e.getMessage())
                    .build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetStockResponse.newBuilder(), e, "ProductGrpcService", "getStock");
            return;
        }
        responseObserver.onCompleted();
    }

    private Long parseLong(String value) {
        return ProtoConversionUtils.parseLongRequired(value, "數字欄位");
    }

    private int parseInt(String value) {
        return ProtoConversionUtils.parseIntRequired(value, "數字欄位");
    }

    private String formatLongOrZero(Long value) {
        return ProtoConversionUtils.formatAmount(value);
    }

    private String formatInt(Integer value) {
        return value == null ? "0" : ProtoConversionUtils.formatInt(value);
    }

    private String mapStockStatus(StockService.StockResult result) {
        return switch (result) {
            case SUCCESS -> StockOperationStatus.SUCCESS.value();
            case INSUFFICIENT_STOCK -> StockOperationStatus.INSUFFICIENT_STOCK.value();
            case ALREADY_APPLIED -> StockOperationStatus.ALREADY_APPLIED.value();
            case NOOP_NOT_FOUND -> StockOperationStatus.NOOP_NOT_FOUND.value();
            case SYSTEM_ERROR -> StockOperationStatus.SYSTEM_ERROR.value();
        };
    }

    @Override
    public void getProductSimple(GetProductSimpleRequest request,
                                  StreamObserver<GetProductSimpleResponse> responseObserver) {
        try {
            String skuIdStr = request.getSkuId();
            if (skuIdStr == null || skuIdStr.isEmpty()) {
                responseObserver.onNext(GetProductSimpleResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("sku_id 不可為空")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            Long skuId = parseLong(skuIdStr);

            var skuOpt = productService.findSkuById(skuId);
            if (skuOpt.isEmpty()) {
                responseObserver.onNext(GetProductSimpleResponse.newBuilder()
                        .setCode(GrpcResponseCode.NOT_FOUND.code())
                        .setMessage("SKU 不存在")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            var sku = skuOpt.get();

            var productOpt = productService.findProductById(sku.getProductId());
            if (productOpt.isEmpty()) {
                responseObserver.onNext(GetProductSimpleResponse.newBuilder()
                        .setCode(GrpcResponseCode.NOT_FOUND.code())
                        .setMessage("商品不存在")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            var product = productOpt.get();

            boolean isActive = ProductStatus.ACTIVE.value().equals(product.getStatus()) && product.getDeletedAt() == null;

            String imageObjectKey = "";
            if (product.getGallery() != null && !product.getGallery().isEmpty()) {
                var firstImage = product.getGallery().get(0);
                if (firstImage.getObjectKey() != null) {
                    imageObjectKey = firstImage.getObjectKey();
                }
            }

            Long effectivePrice = sku.getSalePrice() != null ? sku.getSalePrice() : sku.getPrice();
            var info = ProductSimpleInfo.newBuilder()
                    .setSkuId(skuIdStr)
                    .setStoreId(formatLongOrZero(product.getStoreId()))
                    .setIsActive(isActive)
                    .setName(product.getName())
                    .setPrice(formatLongOrZero(effectivePrice))
                    .setListPrice(formatLongOrZero(sku.getPrice()))
                    .setMaxLimit(formatInt(sku.getStockQty()))
                    .setProductId(formatLongOrZero(product.getId()))
                    .setSkuName(sku.getSkuName() != null ? sku.getSkuName() : "")
                    .setImageObjectKey(imageObjectKey)
                    .build();

            responseObserver.onNext(GetProductSimpleResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setData(info)
                    .build());
            responseObserver.onCompleted();

            log.info("ProductGrpcService.getProductSimple.success", "查詢商品簡化資訊成功",
                    "skuId", skuIdStr);

        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetProductSimpleResponse.newBuilder(), e, "ProductGrpcService", "getProductSimple");
        }
    }

    @Override
    public void batchGetSkuCartInfo(BatchGetSkuCartInfoRequest request,
                                     StreamObserver<BatchGetSkuCartInfoResponse> responseObserver) {
        try {
            List<String> rawIds = request.getSkuIdsList();

            if (rawIds.isEmpty()) {
                responseObserver.onNext(BatchGetSkuCartInfoResponse.newBuilder()
                        .setCode(GrpcResponseCode.SUCCESS.code())
                        .setMessage("查詢成功")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            if (rawIds.size() > 200) {
                responseObserver.onNext(BatchGetSkuCartInfoResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("SKU ID 數量不可超過 200")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            List<Long> skuIds = new java.util.ArrayList<>();
            for (String idStr : rawIds) {
                Long id = ProtoConversionUtils.parseLongOrNull(idStr);
                if (id != null) {
                    skuIds.add(id);
                }
            }

            List<SkuCartProjection> projections = productService.findSkuCartInfoByIds(skuIds);

            BatchGetSkuCartInfoResponse.Builder responseBuilder = BatchGetSkuCartInfoResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("查詢成功");

            int includedCount = 0;
            int orphanCount = 0;
            for (SkuCartProjection p : projections) {
                if (p.productStatus() == null) {
                    orphanCount++;
                    log.warn("productOrphan",
                            String.format("SKU 對應的 product 查無，已從 response 排除 skuId=%d productId=%d",
                                    p.skuId(), p.productId()),
                            "skuId", String.valueOf(p.skuId()));
                    continue;
                }

                boolean isActive = ProductStatus.ACTIVE.value().equals(p.productStatus())
                        && p.productDeletedAt() == null;
                int stockQty = p.stockQty() != null ? p.stockQty() : 0;

                if (!isActive || stockQty <= 0) {
                    log.info("unpurchasable",
                            String.format("SKU 即時判定為不可購買 skuId=%d productId=%d status=%s deletedAt=%s stockQty=%d",
                                    p.skuId(), p.productId(), p.productStatus(),
                                    String.valueOf(p.productDeletedAt()), stockQty),
                            "skuId", String.valueOf(p.skuId()));
                }

                Set<String> temps = parseDeliveryTemps(p.shippingMethodJson(), p.skuId());

                Long effectivePrice = p.salePrice() != null ? p.salePrice() : p.price();
                SkuCartInfo info = SkuCartInfo.newBuilder()
                        .setStockQty(ProtoConversionUtils.formatInt(stockQty))
                        .addAllDeliveryTemps(temps)
                        .setPrice(ProtoConversionUtils.formatLong(effectivePrice))
                        .setListPrice(ProtoConversionUtils.formatLong(p.price()))
                        .setIsActive(isActive)
                        .build();

                responseBuilder.putSkus(ProtoConversionUtils.formatLong(p.skuId()), info);
                includedCount++;
            }

            responseObserver.onNext(responseBuilder.build());
            responseObserver.onCompleted();

            log.info("success",
                    String.format("批次查詢 SKU 購物車資訊成功 requested=%d included=%d orphan=%d",
                            skuIds.size(), includedCount, orphanCount));

        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, BatchGetSkuCartInfoResponse.newBuilder(), e, "ProductGrpcService", "batchGetSkuCartInfo");
        }
    }

    private Set<String> parseDeliveryTemps(String shippingMethodJson, Long skuId) {
        if (shippingMethodJson == null || shippingMethodJson.isEmpty() || "null".equals(shippingMethodJson)) {
            return java.util.Collections.emptySet();
        }
        try {
            List<ProductSkuEntity.ShippingMethodItem> items = SHIPPING_METHOD_MAPPER.readValue(
                    shippingMethodJson, SHIPPING_METHOD_TYPE_REF);
            Set<String> temps = new java.util.LinkedHashSet<>();
            for (ProductSkuEntity.ShippingMethodItem item : items) {
                if (item.getTemperature() != null && !item.getTemperature().isEmpty()) {
                    temps.add(item.getTemperature());
                }
            }
            return temps;
        } catch (Exception e) {
            log.warn("shippingMethodParseFailed",
                    String.format("shipping_method JSON 解析失敗 skuId=%d error=%s",
                            skuId, e.getMessage()),
                    "skuId", String.valueOf(skuId));
            return java.util.Collections.emptySet();
        }
    }

    @Override
    public void batchGetProductForCheckout(BatchGetProductForCheckoutRequest request,
                                            StreamObserver<BatchGetProductForCheckoutResponse> responseObserver) {
        try {
            List<String> rawIds = request.getSkuIdsList();

            if (rawIds.isEmpty()) {
                responseObserver.onNext(BatchGetProductForCheckoutResponse.newBuilder()
                        .setCode(GrpcResponseCode.SUCCESS.code())
                        .build());
                responseObserver.onCompleted();
                return;
            }

            if (rawIds.size() > 100) {
                responseObserver.onNext(BatchGetProductForCheckoutResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .build());
                responseObserver.onCompleted();
                return;
            }

            List<Long> skuIds = new java.util.ArrayList<>();
            for (String idStr : rawIds) {
                Long id = ProtoConversionUtils.parseLongOrNull(idStr);
                if (id != null) {
                    skuIds.add(id);
                }
            }

            List<ProductSkuEntity> skus = productService.findSkusByIds(skuIds);

            Set<Long> productIds = new java.util.HashSet<>();
            for (ProductSkuEntity sku : skus) {
                productIds.add(sku.getProductId());
            }
            Map<Long, ProductEntity> productMap = new java.util.HashMap<>();
            if (!productIds.isEmpty()) {
                var products = productService.findProductsByIds(new java.util.ArrayList<>(productIds));
                for (var p : products) {
                    productMap.put(p.getId(), p);
                }
            }

            BatchGetProductForCheckoutResponse.Builder responseBuilder = BatchGetProductForCheckoutResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code());

            for (ProductSkuEntity sku : skus) {
                ProductEntity product = productMap.get(sku.getProductId());
                if (product == null) {
                    continue;
                }

                boolean isActive = ProductStatus.ACTIVE.value().equals(product.getStatus())
                        && product.getDeletedAt() == null;

                Long effectivePrice = sku.getSalePrice() != null ? sku.getSalePrice() : sku.getPrice();

                String imageObjectKey = "";
                if (product.getGallery() != null && !product.getGallery().isEmpty()) {
                    var first = product.getGallery().get(0);
                    if (first != null && first.getObjectKey() != null) {
                        imageObjectKey = first.getObjectKey();
                    }
                }

                ProductForCheckoutInfo.Builder infoBuilder = ProductForCheckoutInfo.newBuilder()
                        .setSkuId(ProtoConversionUtils.formatLong(sku.getId()))
                        .setProductId(ProtoConversionUtils.formatLong(product.getId()))
                        .setStoreId(ProtoConversionUtils.formatLong(product.getStoreId()))
                        .setIsActive(isActive)
                        .setPrice(ProtoConversionUtils.formatLong(effectivePrice))
                        .setListPrice(ProtoConversionUtils.formatLong(sku.getPrice()))
                        .setSalePrice(sku.getSalePrice() != null ? ProtoConversionUtils.formatLong(sku.getSalePrice()) : "")
                        .setStockQty(ProtoConversionUtils.formatInt(sku.getStockQty()))
                        .setSkuName(sku.getSkuName() != null ? sku.getSkuName() : "")
                        .setProductName(product.getName() != null ? product.getName() : "")
                        .setImageObjectKey(imageObjectKey)
                        .setWeight(sku.getWeight() != null ? sku.getWeight().toPlainString() : "0")
                        .setUnit(sku.getUnit() != null ? sku.getUnit() : "")
                        .setLengthCm(sku.getLengthCm() != null ? sku.getLengthCm().toPlainString() : "0")
                        .setWidthCm(sku.getWidthCm() != null ? sku.getWidthCm().toPlainString() : "0")
                        .setHeightCm(sku.getHeightCm() != null ? sku.getHeightCm().toPlainString() : "0");

                String temperature = "";
                if (sku.getShippingMethod() != null) {
                    for (var item : sku.getShippingMethod()) {
                        if (item == null) continue;
                        infoBuilder.addShippingMethods(ShippingMethod.newBuilder()
                                .setType(item.getType() != null ? item.getType() : "")
                                .setTemperature(item.getTemperature() != null ? item.getTemperature() : "")
                                .setFreeThreshold(item.getFreeThreshold() != null ? item.getFreeThreshold() : "")
                                .setFeePayer(item.getFeePayer() != null ? item.getFeePayer() : "")
                                .build());
                        if (temperature.isEmpty() && item.getTemperature() != null && !item.getTemperature().isEmpty()) {
                            temperature = item.getTemperature();
                        }
                    }
                }
                infoBuilder.setTemperature(temperature);

                responseBuilder.putData(ProtoConversionUtils.formatLong(sku.getId()), infoBuilder.build());
            }

            responseObserver.onNext(responseBuilder.build());
            responseObserver.onCompleted();

            log.info("ProductGrpcService.batchGetProductForCheckout.success",
                    "結帳鏈路批次查詢成功，requested=" + skuIds.size() + " returned=" + responseBuilder.getDataCount());

        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, BatchGetProductForCheckoutResponse.newBuilder(), e,
                    "ProductGrpcService", "batchGetProductForCheckout");
        }
    }

    @Override
    public void getProductsByIDs(GetProductsByIDsRequest request,
                                  StreamObserver<GetProductsByIDsResponse> responseObserver) {
        try {
            List<String> rawIds = request.getProductIdsList();

            if (rawIds.isEmpty()) {
                responseObserver.onNext(GetProductsByIDsResponse.newBuilder()
                        .setCode(GrpcResponseCode.SUCCESS.code())
                        .setMessage("查詢成功")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            if (rawIds.size() > 100) {
                responseObserver.onNext(GetProductsByIDsResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("商品 ID 數量不可超過 100")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            List<Long> productIds = new java.util.ArrayList<>();
            for (String idStr : rawIds) {
                try {
                    productIds.add(Long.parseLong(idStr));
                } catch (NumberFormatException ignored) {
                }
            }

            boolean includeInactive = request.getIncludeInactive();
            log.info("ProductGrpcService.getProductsByIDs.start",
                    "開始批次查詢商品，product_ids=" + productIds + "，include_inactive=" + includeInactive);
            List<ProductListItemDTO> items = productService.getProductsByIds(productIds, includeInactive);

            GetProductsByIDsResponse.Builder responseBuilder = GetProductsByIDsResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("查詢成功");

            for (ProductListItemDTO item : items) {
                responseBuilder.addProducts(protoConverter.toProductListItemProto(item));
            }

            responseObserver.onNext(responseBuilder.build());
            responseObserver.onCompleted();

            log.info("ProductGrpcService.getProductsByIDs.success",
                    "批次查詢商品成功，requested=" + rawIds.size() + "，returned=" + items.size());

        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetProductsByIDsResponse.newBuilder(), e, "ProductGrpcService", "getProductsByIDs");
        }
    }

    @Override
    public void getRelatedProducts(GetRelatedProductsRequest request,
            StreamObserver<GetRelatedProductsResponse> responseObserver) {
        try {
            String productId = request.getProductId();
            if (productId.isEmpty()) {
                responseObserver.onNext(GetRelatedProductsResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("product_id 為必填欄位")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            int limit = 8;
            if (!request.getLimit().isEmpty()) {
                try {
                    int parsed = Integer.parseInt(request.getLimit());
                    if (parsed > 0 && parsed <= 20) {
                        limit = parsed;
                    }
                } catch (NumberFormatException ignored) {
                }
            }

            ProductDetailDTO product;
            try {
                product = productService.getPublicProduct(productId);
            } catch (ProductNotFoundException e) {
                responseObserver.onNext(GetRelatedProductsResponse.newBuilder()
                        .setCode(GrpcResponseCode.SUCCESS.code())
                        .setMessage("查詢成功")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            ProductQueryDTO query = ProductQueryDTO.builder()
                    .categoryIds(product.getCategoryId() != null
                            ? java.util.List.of(product.getCategoryId())
                            : null)
                    .status(ProductStatus.ACTIVE.value())
                    .page(1)
                    .pageSize(limit + 1)
                    .publicApi(true)
                    .build();

            ProductListResultDTO result = productService.getProductList(query);

            GetRelatedProductsResponse.Builder responseBuilder = GetRelatedProductsResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("查詢成功");

            int count = 0;
            for (ProductListItemDTO item : result.getProducts()) {
                if (item.getId().equals(productId)) {
                    continue;
                }
                responseBuilder.addProducts(protoConverter.toProductListItemProto(item));
                count++;
                if (count >= limit) {
                    break;
                }
            }

            responseObserver.onNext(responseBuilder.build());
            log.info("ProductGrpcService.getRelatedProducts.success",
                    "查詢相關商品成功，product_id=" + productId + "，returned=" + count);

        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, GetRelatedProductsResponse.newBuilder(), e, "ProductGrpcService", "getRelatedProducts");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void deleteProduct(DeleteProductRequest request, StreamObserver<DeleteProductResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.SELLER);

            if (request.getProductId().isEmpty()) {
                responseObserver.onNext(DeleteProductResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("product_id 為必填欄位")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            productService.softDeleteProduct(request.getProductId(), request.getStoreId());

            responseObserver.onNext(DeleteProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("商品刪除成功")
                    .build());

            log.info("ProductGrpcService.deleteProduct.success", "商品軟刪除成功",
                    "product_id", request.getProductId());

        } catch (ProductNotFoundException e) {
            responseObserver.onNext(DeleteProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.NOT_FOUND.code())
                    .setMessage("商品不存在")
                    .build());
        } catch (ProductAccessDeniedException e) {
            responseObserver.onNext(DeleteProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.NOT_FOUND.code())
                    .setMessage("商品不存在")
                    .build());
        } catch (IllegalStateException e) {
            responseObserver.onNext(DeleteProductResponse.newBuilder()
                    .setCode(GrpcResponseCode.INVALID_PARAM.code())
                    .setMessage(e.getMessage())
                    .build());
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(DeleteProductResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, DeleteProductResponse.newBuilder(), e, "ProductGrpcService", "deleteProduct");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void verifyCertification(VerifyCertificationRequest request,
                                    StreamObserver<VerifyCertificationResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.SELLER);

            String certNo = request.getCertNo();
            String type = request.getType();

            if (certNo == null || certNo.isBlank()) {
                responseObserver.onNext(VerifyCertificationResponse.newBuilder()
                        .setCode(GrpcResponseCode.CERT_NO_REQUIRED.code())
                        .setMessage(GrpcResponseCode.CERT_NO_REQUIRED.message())
                        .build());
                responseObserver.onCompleted();
                return;
            }

            if (!CertificationType.isValidValue(type)) {
                log.warn("verifyCertification.invalidType", "收到無效的認證類型", "type", type);
                responseObserver.onNext(VerifyCertificationResponse.newBuilder()
                        .setCode(GrpcResponseCode.CERT_TYPE_INVALID.code())
                        .setMessage(GrpcResponseCode.CERT_TYPE_INVALID.message())
                        .build());
                responseObserver.onCompleted();
                return;
            }

            CertificationType certType = CertificationType.fromValue(type);

            if (!CertificationTypeRules.isVerifiable(certType)) {
                responseObserver.onNext(VerifyCertificationResponse.newBuilder()
                        .setCode(GrpcResponseCode.CERT_TYPE_NOT_VERIFIABLE.code())
                        .setMessage(GrpcResponseCode.CERT_TYPE_NOT_VERIFIABLE.message())
                        .build());
                responseObserver.onCompleted();
                return;
            }

            if (!GovCertificationService.isValidCertNo(certNo)) {
                log.warn("verifyCertification.invalidCertNo", "認證編號含不合法字元或超出長度上限");
                responseObserver.onNext(VerifyCertificationResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("認證編號格式不正確")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            GovCertificationService.GovVerifyResult verifyResult =
                    govCertificationService.verifyDetailed(certNo, certType);

            responseObserver.onNext(VerifyCertificationResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setExists(verifyResult.exists())
                    .setResult(toGovVerifyResultProto(verifyResult))
                    .build());

        } catch (GovCertificationService.GovApiUnavailableException e) {
            responseObserver.onNext(VerifyCertificationResponse.newBuilder()
                    .setCode(GrpcResponseCode.GOV_CERT_API_UNAVAILABLE.code())
                    .setMessage(e.getMessage())
                    .build());
        } catch (GovCertificationService.GovApiResponseException e) {
            responseObserver.onNext(VerifyCertificationResponse.newBuilder()
                    .setCode(GrpcResponseCode.GOV_CERT_API_RESPONSE_INVALID.code())
                    .setMessage(e.getMessage())
                    .build());
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(VerifyCertificationResponse.newBuilder()
                    .setCode(e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                            ? GrpcResponseCode.UNAUTHORIZED.code()
                            : GrpcResponseCode.PERMISSION_DENIED.code())
                    .setMessage(e.getStatus().getDescription())
                    .build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, VerifyCertificationResponse.newBuilder(), e, "ProductGrpcService", "verifyCertification");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void listProductsByCategoryForAdmin(ListProductsByCategoryForAdminRequest request,
                                               StreamObserver<ListProductsByCategoryForAdminResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.ADMIN);

            long categoryId = ProtoConversionUtils.parseLongOrDefault(request.getCategoryId(), 0L);
            int page = (int) ProtoConversionUtils.parseLongOrDefault(request.getPage(), 1L);
            int pageSize = (int) ProtoConversionUtils.parseLongOrDefault(request.getPageSize(), 20L);

            ProductListResultDTO result = productService.listProductsByCategory(categoryId, page, pageSize);

            ListProductsByCategoryForAdminResponse.Builder builder = ListProductsByCategoryForAdminResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("success")
                    .setTotal(String.valueOf(result.getTotal()))
                    .setPage(String.valueOf(result.getPage()))
                    .setPageSize(String.valueOf(result.getPageSize()));

            for (ProductListItemDTO item : result.getProducts()) {
                builder.addProducts(protoConverter.toProductListItemProto(item));
            }
            responseObserver.onNext(builder.build());

            log.info("listProductsByCategoryForAdmin.success",
                    "category_id=" + categoryId + "，total=" + result.getTotal());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, ListProductsByCategoryForAdminResponse.newBuilder(), e, "ProductGrpcService", "listProductsByCategoryForAdmin");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void batchChangeProductCategoryForAdmin(BatchChangeProductCategoryForAdminRequest request,
                                                   StreamObserver<BatchChangeProductCategoryForAdminResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.ADMIN);

            java.util.List<Long> productIds = request.getProductIdsList().stream()
                    .map(Long::parseLong)
                    .toList();
            Long sourceCategoryId = request.getSourceCategoryId().isEmpty()
                    ? null
                    : Long.parseLong(request.getSourceCategoryId());
            Long targetCategoryId = request.getTargetCategoryId().isEmpty()
                    ? null
                    : Long.parseLong(request.getTargetCategoryId());

            int affected = productService.batchChangeProductCategory(
                    productIds, sourceCategoryId, targetCategoryId, request.getUpdatedBy());

            responseObserver.onNext(BatchChangeProductCategoryForAdminResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("success")
                    .setAffectedCount(String.valueOf(affected))
                    .build());

            log.info("batchChangeProductCategoryForAdmin.success",
                    "affected=" + affected + "，target=" + targetCategoryId);
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver, BatchChangeProductCategoryForAdminResponse.newBuilder(), e, "ProductGrpcService", "batchChangeProductCategoryForAdmin");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void searchHashtags(io.github.will413028.hawkr.product.grpc.SearchHashtagsRequest request,
                               StreamObserver<io.github.will413028.hawkr.product.grpc.SearchHashtagsResponse> responseObserver) {
        try {
            io.github.will413028.hawkr.product.service.HashtagService.SearchMode mode =
                    request.getMode() == io.github.will413028.hawkr.product.grpc.HashtagSearchMode.HASHTAG_SEARCH_CONTAIN
                            ? io.github.will413028.hawkr.product.service.HashtagService.SearchMode.CONTAIN
                            : io.github.will413028.hawkr.product.service.HashtagService.SearchMode.PREFIX;

            java.util.List<io.github.will413028.hawkr.product.service.HashtagService.HashtagDisplayItem> items =
                    hashtagService.searchHashtags(request.getPrefix(), mode, request.getLimit());

            io.github.will413028.hawkr.product.grpc.SearchHashtagsResponse.Builder respBuilder =
                    io.github.will413028.hawkr.product.grpc.SearchHashtagsResponse.newBuilder()
                            .setCode(GrpcResponseCode.SUCCESS.code())
                            .setMessage("success");

            for (io.github.will413028.hawkr.product.service.HashtagService.HashtagDisplayItem h : items) {
                respBuilder.addItems(io.github.will413028.hawkr.product.grpc.HashtagItem.newBuilder()
                        .setName(h.canonicalName() != null ? h.canonicalName() : "")
                        .setDisplayName(h.displayName() != null ? h.displayName() : "")
                        .setProductCount(h.productCount())
                        .build());
            }

            responseObserver.onNext(respBuilder.build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    io.github.will413028.hawkr.product.grpc.SearchHashtagsResponse.newBuilder(), e,
                    "ProductGrpcService", "searchHashtags");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void getPopularHashtags(io.github.will413028.hawkr.product.grpc.GetPopularHashtagsRequest request,
                                   StreamObserver<io.github.will413028.hawkr.product.grpc.GetPopularHashtagsResponse> responseObserver) {
        try {
            java.util.List<io.github.will413028.hawkr.product.dto.response.PopularHashtagItemDTO> records =
                    popularHashtagService.getPopularHashtags(
                            request.getStartFrom(),
                            request.getEndTo(),
                            request.getLimit());

            io.github.will413028.hawkr.product.grpc.GetPopularHashtagsResponse.Builder respBuilder =
                    io.github.will413028.hawkr.product.grpc.GetPopularHashtagsResponse.newBuilder()
                            .setCode(GrpcResponseCode.SUCCESS.code())
                            .setMessage("success");

            for (io.github.will413028.hawkr.product.dto.response.PopularHashtagItemDTO r : records) {
                respBuilder.addRecords(io.github.will413028.hawkr.product.grpc.PopularHashtagItem.newBuilder()
                        .setHashtag(r.getHashtag() != null ? r.getHashtag() : "")
                        .setCount(r.getCount() != null ? r.getCount() : "0")
                        .build());
            }

            responseObserver.onNext(respBuilder.build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    io.github.will413028.hawkr.product.grpc.GetPopularHashtagsResponse.newBuilder(), e,
                    "ProductGrpcService", "getPopularHashtags");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void getPublicOriginsSummary(
            io.github.will413028.hawkr.product.grpc.GetPublicOriginsSummaryRequest request,
            StreamObserver<io.github.will413028.hawkr.product.grpc.GetPublicOriginsSummaryResponse> responseObserver) {
        try {
            Long categoryId = null;
            String rawCat = request.getCategoryId();
            if (rawCat != null && !rawCat.isEmpty() && !"0".equals(rawCat)) {
                try {
                    long parsed = Long.parseLong(rawCat);
                    if (parsed > 0) categoryId = parsed;
                } catch (NumberFormatException nfe) {
                    throw new IllegalArgumentException("category_id 必須為數字字串");
                }
            }

            List<io.github.will413028.hawkr.product.repository.ProductRepository.OriginSummaryRow> rows =
                    productService.getPublicOriginsSummary(categoryId, request.getLimit());

            io.github.will413028.hawkr.product.grpc.GetPublicOriginsSummaryResponse.Builder respBuilder =
                    io.github.will413028.hawkr.product.grpc.GetPublicOriginsSummaryResponse.newBuilder()
                            .setCode(GrpcResponseCode.SUCCESS.code())
                            .setMessage("success");

            for (var row : rows) {
                respBuilder.addRecords(io.github.will413028.hawkr.product.grpc.OriginSummaryItem.newBuilder()
                        .setOrigin(row.getOrigin() != null ? row.getOrigin() : "")
                        .setProductCount(row.getProductCount() != null ? row.getProductCount() : "0")
                        .build());
            }

            responseObserver.onNext(respBuilder.build());
            log.info("ProductGrpcService.getPublicOriginsSummary.success",
                    "查詢產地聚合成功，count=" + rows.size());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    io.github.will413028.hawkr.product.grpc.GetPublicOriginsSummaryResponse.newBuilder(), e,
                    "ProductGrpcService", "getPublicOriginsSummary");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void getPublicSellerCitiesSummary(
            io.github.will413028.hawkr.product.grpc.GetPublicSellerCitiesSummaryRequest request,
            StreamObserver<io.github.will413028.hawkr.product.grpc.GetPublicSellerCitiesSummaryResponse> responseObserver) {
        try {
            var rows = productService.getPublicSellerCitiesSummary();
            var response = io.github.will413028.hawkr.product.grpc.GetPublicSellerCitiesSummaryResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("success");
            for (var row : rows) {
                response.addRecords(io.github.will413028.hawkr.product.grpc.SellerCitySummaryItem.newBuilder()
                        .setCityCode(row.cityCode())
                        .setCityName(row.cityName())
                        .setProductCount(Long.toString(row.productCount()))
                        .setSellerCount(Long.toString(row.sellerCount()))
                        .addAllPreviewStoreIds(row.previewStoreIds())
                        .build());
            }
            responseObserver.onNext(response.build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    io.github.will413028.hawkr.product.grpc.GetPublicSellerCitiesSummaryResponse.newBuilder(), e,
                    "ProductGrpcService", "getPublicSellerCitiesSummary");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void listStoreIDsWithPublicProductsInternal(
            io.github.will413028.hawkr.product.grpc.ListStoreIDsWithPublicProductsInternalRequest request,
            StreamObserver<io.github.will413028.hawkr.product.grpc.ListStoreIDsWithPublicProductsInternalResponse> responseObserver) {
        try {
            List<Long> storeIds = productService.listStoreIDsWithPublicProducts();
            var response = io.github.will413028.hawkr.product.grpc.ListStoreIDsWithPublicProductsInternalResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage("success");
            for (Long storeId : storeIds) {
                response.addStoreIds(Long.toString(storeId));
            }
            responseObserver.onNext(response.build());
            log.info("ProductGrpcService.listStoreIDsWithPublicProductsInternal.success",
                    "查詢有公開商品的店家成功，count=" + storeIds.size());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    io.github.will413028.hawkr.product.grpc.ListStoreIDsWithPublicProductsInternalResponse.newBuilder(), e,
                    "ProductGrpcService", "listStoreIDsWithPublicProductsInternal");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void submitProductCertification(SubmitProductCertificationRequest request,
                                           StreamObserver<ProductCertificationApplicationResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.SELLER, AccountType.SELLER_AND_BUYER);

            Long productId = ProtoConversionUtils.parseLongOrNull(request.getProductId());
            if (productId == null) {
                responseObserver.onNext(ProductCertificationApplicationResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("product_id 為必填欄位且必須為數字字串")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity app =
                    certificationApplicationService.submitForSeller(
                            productId, request.getStoreId(), request.getAccountId(),
                            request.getCertificationType(), request.getCertificateNo(),
                            request.getIdempotencyKey());

            responseObserver.onNext(ProductCertificationApplicationResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setData(certificationConverter.toSellerProto(app))
                    .build());
        } catch (IdempotencyConflictException e) {
            responseObserver.onNext(ProductCertificationApplicationResponse.newBuilder()
                    .setCode(GrpcResponseCode.CONFLICT.code()).setMessage(e.getMessage()).build());
        } catch (ProductBusinessException e) {
            responseObserver.onNext(ProductCertificationApplicationResponse.newBuilder()
                    .setCode(e.code()).setMessage(e.getMessage()).build());
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(ProductCertificationApplicationResponse.newBuilder()
                    .setCode(authFailureCode(e)).setMessage(e.getStatus().getDescription()).build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    ProductCertificationApplicationResponse.newBuilder(), e,
                    "ProductGrpcService", "submitProductCertification");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void listProductCertificationApplications(
            ListProductCertificationApplicationsRequest request,
            StreamObserver<ListProductCertificationApplicationsResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.SELLER, AccountType.SELLER_AND_BUYER);

            Long productId = ProtoConversionUtils.parseLongOrNull(request.getProductId());
            if (productId == null) {
                responseObserver.onNext(ListProductCertificationApplicationsResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("product_id 為必填欄位且必須為數字字串")
                        .build());
                responseObserver.onCompleted();
                return;
            }
            int page = parsePage(request.getPage());
            int pageSize = parsePageSize(request.getPageSize());

            ProductCertificationApplicationService.Paged<
                    io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity> paged =
                    certificationApplicationService.listForSeller(
                            productId, request.getStoreId(),
                            emptyToNullString(request.getStatus()), page, pageSize);

            ListProductCertificationApplicationsResponse.Builder builder =
                    ListProductCertificationApplicationsResponse.newBuilder()
                            .setCode(GrpcResponseCode.SUCCESS.code())
                            .setMessage(GrpcResponseCode.SUCCESS.message())
                            .setTotal(String.valueOf(paged.total()))
                            .setPage(String.valueOf(page))
                            .setPageSize(String.valueOf(pageSize));
            paged.records().forEach(app -> builder.addRecords(certificationConverter.toSellerProto(app)));
            responseObserver.onNext(builder.build());
        } catch (ProductBusinessException e) {
            responseObserver.onNext(ListProductCertificationApplicationsResponse.newBuilder()
                    .setCode(e.code()).setMessage(e.getMessage()).build());
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(ListProductCertificationApplicationsResponse.newBuilder()
                    .setCode(authFailureCode(e)).setMessage(e.getStatus().getDescription()).build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    ListProductCertificationApplicationsResponse.newBuilder(), e,
                    "ProductGrpcService", "listProductCertificationApplications");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void withdrawProductCertification(WithdrawProductCertificationRequest request,
                                             StreamObserver<ProductCertificationApplicationResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.SELLER, AccountType.SELLER_AND_BUYER);

            Long productId = ProtoConversionUtils.parseLongOrNull(request.getProductId());
            Long applicationId = ProtoConversionUtils.parseLongOrNull(request.getApplicationId());
            if (productId == null || applicationId == null) {
                responseObserver.onNext(ProductCertificationApplicationResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("product_id 與 application_id 為必填欄位且必須為數字字串")
                        .build());
                responseObserver.onCompleted();
                return;
            }

            io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity app =
                    certificationApplicationService.withdrawForSeller(
                            productId, applicationId, request.getStoreId(), request.getAccountId(),
                            ProtoConversionUtils.parseLongOrNull(request.getExpectedVersion()),
                            request.getIdempotencyKey());

            responseObserver.onNext(ProductCertificationApplicationResponse.newBuilder()
                    .setCode(GrpcResponseCode.SUCCESS.code())
                    .setMessage(GrpcResponseCode.SUCCESS.message())
                    .setData(certificationConverter.toSellerProto(app))
                    .build());
        } catch (IdempotencyConflictException e) {
            responseObserver.onNext(ProductCertificationApplicationResponse.newBuilder()
                    .setCode(GrpcResponseCode.CONFLICT.code()).setMessage(e.getMessage()).build());
        } catch (ProductBusinessException e) {
            responseObserver.onNext(ProductCertificationApplicationResponse.newBuilder()
                    .setCode(e.code()).setMessage(e.getMessage()).build());
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(ProductCertificationApplicationResponse.newBuilder()
                    .setCode(authFailureCode(e)).setMessage(e.getStatus().getDescription()).build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    ProductCertificationApplicationResponse.newBuilder(), e,
                    "ProductGrpcService", "withdrawProductCertification");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void listProductCertificationApplicationsForAdmin(
            ListProductCertificationApplicationsForAdminRequest request,
            StreamObserver<ListProductCertificationApplicationsForAdminResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.ADMIN);

            int page = parsePage(request.getPage());
            int pageSize = parsePageSize(request.getPageSize());

            ProductCertificationApplicationService.Paged<
                    io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity> paged =
                    certificationApplicationService.listForAdmin(
                            emptyToNullString(request.getStatus()),
                            ProtoConversionUtils.parseIntOrNull(request.getCertificationType()),
                            ProtoConversionUtils.parseLongOrNull(request.getStoreId()),
                            emptyToNullString(request.getKeyword()),
                            ProtoConversionUtils.parseIso8601OrNull(request.getSubmittedFrom()),
                            ProtoConversionUtils.parseIso8601OrNull(request.getSubmittedTo()),
                            page, pageSize);

            ListProductCertificationApplicationsForAdminResponse.Builder builder =
                    ListProductCertificationApplicationsForAdminResponse.newBuilder()
                            .setCode(GrpcResponseCode.SUCCESS.code())
                            .setMessage(GrpcResponseCode.SUCCESS.message())
                            .setTotal(String.valueOf(paged.total()))
                            .setPage(String.valueOf(page))
                            .setPageSize(String.valueOf(pageSize));
            Map<Long, ProductPublicationBriefProjection> productBriefs = loadProductBriefsForAdmin(paged.records());
            for (io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity app : paged.records()) {
                builder.addRecords(certificationConverter.toAdminProto(
                        app, productBriefs.get(app.getProductId()), null));
            }
            responseObserver.onNext(builder.build());
        } catch (ProductBusinessException e) {
            responseObserver.onNext(ListProductCertificationApplicationsForAdminResponse.newBuilder()
                    .setCode(e.code()).setMessage(e.getMessage()).build());
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(ListProductCertificationApplicationsForAdminResponse.newBuilder()
                    .setCode(authFailureCode(e)).setMessage(e.getStatus().getDescription()).build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    ListProductCertificationApplicationsForAdminResponse.newBuilder(), e,
                    "ProductGrpcService", "listProductCertificationApplicationsForAdmin");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void getProductCertificationApplicationForAdmin(
            GetProductCertificationApplicationForAdminRequest request,
            StreamObserver<ProductCertificationApplicationAdminResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.ADMIN);
            Long applicationId = requireApplicationId(request.getApplicationId());
            io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity app =
                    certificationApplicationService.getForAdmin(applicationId);
            respondAdminApplication(responseObserver, app);
            return;
        } catch (ProductBusinessException e) {
            responseObserver.onNext(ProductCertificationApplicationAdminResponse.newBuilder()
                    .setCode(e.code()).setMessage(e.getMessage()).build());
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(ProductCertificationApplicationAdminResponse.newBuilder()
                    .setCode(authFailureCode(e)).setMessage(e.getStatus().getDescription()).build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    ProductCertificationApplicationAdminResponse.newBuilder(), e,
                    "ProductGrpcService", "getProductCertificationApplicationForAdmin");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void listProductCertificationAuditLogsForAdmin(
            ListProductCertificationAuditLogsForAdminRequest request,
            StreamObserver<ListProductCertificationAuditLogsForAdminResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.ADMIN);
            Long applicationId = requireApplicationId(request.getApplicationId());
            int page = parsePage(request.getPage());
            int pageSize = parsePageSize(request.getPageSize());

            ProductCertificationApplicationService.Paged<
                    io.github.will413028.hawkr.product.entity.ProductCertificationReviewEventEntity> paged =
                    certificationApplicationService.listAuditLogs(applicationId, page, pageSize);

            ListProductCertificationAuditLogsForAdminResponse.Builder builder =
                    ListProductCertificationAuditLogsForAdminResponse.newBuilder()
                            .setCode(GrpcResponseCode.SUCCESS.code())
                            .setMessage(GrpcResponseCode.SUCCESS.message())
                            .setTotal(String.valueOf(paged.total()))
                            .setPage(String.valueOf(page))
                            .setPageSize(String.valueOf(pageSize));
            paged.records().forEach(event -> builder.addRecords(certificationConverter.toAdminProto(event)));
            responseObserver.onNext(builder.build());
        } catch (ProductBusinessException e) {
            responseObserver.onNext(ListProductCertificationAuditLogsForAdminResponse.newBuilder()
                    .setCode(e.code()).setMessage(e.getMessage()).build());
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(ListProductCertificationAuditLogsForAdminResponse.newBuilder()
                    .setCode(authFailureCode(e)).setMessage(e.getStatus().getDescription()).build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    ListProductCertificationAuditLogsForAdminResponse.newBuilder(), e,
                    "ProductGrpcService", "listProductCertificationAuditLogsForAdmin");
            return;
        }
        responseObserver.onCompleted();
    }

    @Override
    public void approveProductCertificationForAdmin(
            ReviewProductCertificationForAdminRequest request,
            StreamObserver<ProductCertificationApplicationAdminResponse> responseObserver) {
        reviewForAdmin(request, responseObserver, "approveProductCertificationForAdmin",
                (applicationId, expectedVersion) -> certificationApplicationService.approveForAdmin(
                        applicationId, expectedVersion, request.getAccountId(),
                        emptyToNullString(request.getPublicReason()),
                        emptyToNullString(request.getInternalNote()),
                        request.getIdempotencyKey()));
    }

    @Override
    public void rejectProductCertificationForAdmin(
            ReviewProductCertificationForAdminRequest request,
            StreamObserver<ProductCertificationApplicationAdminResponse> responseObserver) {
        reviewForAdmin(request, responseObserver, "rejectProductCertificationForAdmin",
                (applicationId, expectedVersion) -> certificationApplicationService.rejectForAdmin(
                        applicationId, expectedVersion, request.getAccountId(),
                        emptyToNullString(request.getReasonCode()),
                        emptyToNullString(request.getPublicReason()),
                        emptyToNullString(request.getInternalNote()),
                        request.getIdempotencyKey()));
    }

    @Override
    public void revokeProductCertificationForAdmin(
            ReviewProductCertificationForAdminRequest request,
            StreamObserver<ProductCertificationApplicationAdminResponse> responseObserver) {
        reviewForAdmin(request, responseObserver, "revokeProductCertificationForAdmin",
                (applicationId, expectedVersion) -> certificationApplicationService.revokeForAdmin(
                        applicationId, expectedVersion, request.getAccountId(),
                        emptyToNullString(request.getReasonCode()),
                        emptyToNullString(request.getPublicReason()),
                        emptyToNullString(request.getInternalNote()),
                        request.getIdempotencyKey()));
    }

    @Override
    public void reverifyProductCertificationForAdmin(
            ReverifyProductCertificationForAdminRequest request,
            StreamObserver<ProductCertificationApplicationAdminResponse> responseObserver) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.ADMIN);
            Long applicationId = requireApplicationId(request.getApplicationId());
            io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity app =
                    certificationApplicationService.reverifyForAdmin(
                            applicationId, request.getAccountId(), request.getIdempotencyKey());
            respondAdminApplication(responseObserver, app);
            return;
        } catch (IdempotencyConflictException e) {
            responseObserver.onNext(ProductCertificationApplicationAdminResponse.newBuilder()
                    .setCode(GrpcResponseCode.CONFLICT.code()).setMessage(e.getMessage()).build());
        } catch (ProductBusinessException e) {
            responseObserver.onNext(ProductCertificationApplicationAdminResponse.newBuilder()
                    .setCode(e.code()).setMessage(e.getMessage()).build());
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(ProductCertificationApplicationAdminResponse.newBuilder()
                    .setCode(authFailureCode(e)).setMessage(e.getStatus().getDescription()).build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    ProductCertificationApplicationAdminResponse.newBuilder(), e,
                    "ProductGrpcService", "reverifyProductCertificationForAdmin");
            return;
        }
        responseObserver.onCompleted();
    }

    @FunctionalInterface
    private interface AdminReviewAction {
        io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity apply(
                Long applicationId, Long expectedVersion);
    }

    private void reviewForAdmin(ReviewProductCertificationForAdminRequest request,
                                StreamObserver<ProductCertificationApplicationAdminResponse> responseObserver,
                                String event,
                                AdminReviewAction action) {
        try {
            GrpcAuthContext.requireAccountType(AccountType.ADMIN);
            Long applicationId = requireApplicationId(request.getApplicationId());
            Long expectedVersion = ProtoConversionUtils.parseLongOrNull(request.getExpectedVersion());
            if (expectedVersion == null) {
                responseObserver.onNext(ProductCertificationApplicationAdminResponse.newBuilder()
                        .setCode(GrpcResponseCode.INVALID_PARAM.code())
                        .setMessage("expected_version 為必填欄位且必須為數字字串")
                        .build());
                responseObserver.onCompleted();
                return;
            }
            io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity app =
                    action.apply(applicationId, expectedVersion);
            respondAdminApplication(responseObserver, app);
            return;
        } catch (IdempotencyConflictException e) {
            log.warn("ProductGrpcService." + event + ".idempotencyConflict", e.getMessage());
            responseObserver.onNext(ProductCertificationApplicationAdminResponse.newBuilder()
                    .setCode(GrpcResponseCode.CONFLICT.code()).setMessage(e.getMessage()).build());
            responseObserver.onCompleted();
            return;
        } catch (ProductBusinessException e) {
            log.warn("ProductGrpcService." + event + ".businessFailed",
                    "code=" + e.code() + "，msg=" + e.getMessage());
            responseObserver.onNext(ProductCertificationApplicationAdminResponse.newBuilder()
                    .setCode(e.code()).setMessage(e.getMessage()).build());
        } catch (IllegalArgumentException e) {
            responseObserver.onNext(ProductCertificationApplicationAdminResponse.newBuilder()
                    .setCode(GrpcResponseCode.INVALID_PARAM.code()).setMessage(e.getMessage()).build());
        } catch (StatusRuntimeException e) {
            responseObserver.onNext(ProductCertificationApplicationAdminResponse.newBuilder()
                    .setCode(authFailureCode(e)).setMessage(e.getStatus().getDescription()).build());
        } catch (Exception e) {
            GrpcErrorHandler.handleException(responseObserver,
                    ProductCertificationApplicationAdminResponse.newBuilder(), e,
                    "ProductGrpcService", event);
            return;
        }
        responseObserver.onCompleted();
    }

    private void respondAdminApplication(
            StreamObserver<ProductCertificationApplicationAdminResponse> responseObserver,
            io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity app) {
        ProductPublicationBriefProjection productBrief =
                loadProductBriefsForAdmin(List.of(app)).get(app.getProductId());
        io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity currentApproved =
                certificationApplicationService.findCurrentApproved(app).orElse(null);
        responseObserver.onNext(ProductCertificationApplicationAdminResponse.newBuilder()
                .setCode(GrpcResponseCode.SUCCESS.code())
                .setMessage(GrpcResponseCode.SUCCESS.message())
                .setData(certificationConverter.toAdminProto(app, productBrief, currentApproved))
                .build());
        responseObserver.onCompleted();
    }

    private Map<Long, ProductPublicationBriefProjection> loadProductBriefsForAdmin(
            List<io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity> apps) {
        if (apps.isEmpty()) {
            return Map.of();
        }
        Set<Long> ids = apps.stream()
                .map(io.github.will413028.hawkr.product.entity.ProductCertificationApplicationEntity::getProductId)
                .collect(java.util.stream.Collectors.toSet());
        Map<Long, ProductPublicationBriefProjection> briefs = new java.util.HashMap<>();
        for (ProductPublicationBriefProjection brief
                : productRepository.findPublicationBriefByIdsIncludingDeleted(ids)) {
            briefs.put(brief.id(), brief);
        }
        return briefs;
    }

    private Long requireApplicationId(String raw) {
        Long applicationId = ProtoConversionUtils.parseLongOrNull(raw);
        if (applicationId == null) {
            throw new ProductBusinessException(GrpcResponseCode.CERT_APPLICATION_NOT_FOUND);
        }
        return applicationId;
    }

    private static int parsePage(String raw) {
        int page = ProtoConversionUtils.parseIntOrDefault(raw, 1);
        return page < 1 ? 1 : page;
    }

    private static int parsePageSize(String raw) {
        int pageSize = ProtoConversionUtils.parseIntOrDefault(raw, 20);
        if (pageSize < 1) {
            return 20;
        }
        return Math.min(pageSize, 100);
    }

    private static String emptyToNullString(String value) {
        return value == null || value.isBlank() ? null : value;
    }

    private static void addCertificationWarnings(
            ProductWriteOutcome outcome,
            java.util.function.Consumer<CertificationWarning> sink) {
        for (io.github.will413028.hawkr.product.dto.response.CertificationWarningDTO warning
                : outcome.certificationWarnings()) {
            sink.accept(CertificationWarning.newBuilder()
                    .setCertificationType(warning.certificationType())
                    .setCertificateNo(warning.certificateNo())
                    .setReason(warning.reason())
                    .setMessage(warning.message())
                    .build());
        }
    }

    private static GovVerifyResult toGovVerifyResultProto(GovCertificationService.GovVerifyResult r) {
        GovVerifyResult.Builder builder = GovVerifyResult.newBuilder()
                .setCertType(nullSafe(r.certType()))
                .setCertNo(nullSafe(r.certNo()))
                .setQueriedAt(nullSafe(r.queriedAt()))
                .setFound(r.found())
                .setValidity(r.validity() == null ? "" : r.validity().name())
                .setStatusRaw(nullSafe(r.statusRaw()))
                .setExpiresOn(nullSafe(r.expiresOn()))
                .setHolderName(nullSafe(r.holderName()))
                .setHolderAddress(nullSafe(r.holderAddress()))
                .setIssuerName(nullSafe(r.issuerName()))
                .setProductSummary(nullSafe(r.productSummary()))
                .setMatchedCount(String.valueOf(r.matchedCount()));
        if (r.rawExcerpt() != null) {
            builder.setRawExcerptJson(r.rawExcerpt().toString());
        }
        return builder.build();
    }

    private static String nullSafe(String value) {
        return value == null ? "" : value;
    }

    private static int authFailureCode(StatusRuntimeException e) {
        return e.getStatus().getCode() == Status.Code.UNAUTHENTICATED
                ? GrpcResponseCode.UNAUTHORIZED.code()
                : GrpcResponseCode.PERMISSION_DENIED.code();
    }
}
