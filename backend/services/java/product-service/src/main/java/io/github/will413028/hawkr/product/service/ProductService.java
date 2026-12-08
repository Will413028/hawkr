package io.github.will413028.hawkr.product.service;

import io.github.will413028.hawkr.common.grpc.DelegationContextValidator;
import io.github.will413028.hawkr.common.grpc.DelegationDeniedException;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.code.AssetReferenceType;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.common.utils.code.ProductStatus;
import io.github.will413028.hawkr.common.utils.code.CodeMetaValidator;
import io.github.will413028.hawkr.common.utils.code.WeightUnit;
import io.github.will413028.hawkr.common.utils.validation.InputValidator;
import io.github.will413028.hawkr.product.exception.ProductAccessDeniedException;
import io.github.will413028.hawkr.product.exception.ProductBusinessException;
import io.github.will413028.hawkr.product.converter.ProductEntityConverter;
import io.github.will413028.hawkr.product.converter.ProductSkuConverter;
import io.github.will413028.hawkr.product.dto.request.*;
import io.github.will413028.hawkr.product.dto.response.*;
import io.github.will413028.hawkr.product.entity.ProductEntity;
import io.github.will413028.hawkr.product.entity.ProductSkuEntity;
import io.github.will413028.hawkr.product.entity.projection.SkuNameProjection;
import io.github.will413028.hawkr.product.exception.ProductNotFoundException;
import io.github.will413028.hawkr.product.exception.ProductPublicNotFoundException;
import io.github.will413028.hawkr.product.grpc.client.MediaGrpcClient;
import io.github.will413028.hawkr.product.grpc.client.SellerGrpcClient;
import io.github.will413028.hawkr.product.repository.ProductRepository;
import io.github.will413028.hawkr.product.repository.ProductSkuRepository;
import io.github.will413028.hawkr.seller.grpc.SellerMeta;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.math.BigDecimal;
import java.util.*;
import java.util.stream.Collectors;

@Service
public class ProductService {
    private static final ObsLogger log = ObsLogger.forClass(ProductService.class);

    private static final int REFLOW_CAS_ATTEMPTS = 2;

    private final ProductRepository productRepository;
    private final ProductSkuRepository productSkuRepository;
    private final ProductEntityConverter productEntityConverter;
    private final ProductSkuConverter productSkuConverter;
    private final IdempotencyService idempotencyService;
    private final MediaGrpcClient mediaGrpcClient;
    private final ProductCacheService cacheService;
    private final CategoryService categoryService;
    private final SellerGrpcClient sellerGrpcClient;
    private final HashtagService hashtagService;
    private final ProductCascadeService productCascadeService;
    private final SellerInfoAssembler sellerInfoAssembler;
    private final io.github.will413028.hawkr.product.grpc.client.BuyerGrpcClient buyerGrpcClient;
    private final io.github.will413028.hawkr.product.mq.ProductEventPublisher productEventPublisher;
    private final ProductRevalidationService productRevalidationService;
    private final io.github.will413028.hawkr.product.service.helper.ProductMediaReferenceLinker mediaReferenceLinker;
    private final ProductCertificationApplicationService certificationApplicationService;
    private final io.github.will413028.hawkr.product.repository.StoreExposureRepository storeExposureRepository;

    public ProductService(
            ProductRepository productRepository,
            ProductSkuRepository productSkuRepository,
            ProductEntityConverter productEntityConverter,
            ProductSkuConverter productSkuConverter,
            IdempotencyService idempotencyService,
            MediaGrpcClient mediaGrpcClient,
            ProductCacheService cacheService,
            CategoryService categoryService,
            SellerGrpcClient sellerGrpcClient,
            HashtagService hashtagService,
            ProductCascadeService productCascadeService,
            SellerInfoAssembler sellerInfoAssembler,
            io.github.will413028.hawkr.product.grpc.client.BuyerGrpcClient buyerGrpcClient,
            io.github.will413028.hawkr.product.mq.ProductEventPublisher productEventPublisher,
            ProductRevalidationService productRevalidationService,
            io.github.will413028.hawkr.product.service.helper.ProductMediaReferenceLinker mediaReferenceLinker,
            ProductCertificationApplicationService certificationApplicationService,
            io.github.will413028.hawkr.product.repository.StoreExposureRepository storeExposureRepository
    ) {
        this.productRepository = productRepository;
        this.productSkuRepository = productSkuRepository;
        this.productEntityConverter = productEntityConverter;
        this.productSkuConverter = productSkuConverter;
        this.idempotencyService = idempotencyService;
        this.mediaGrpcClient = mediaGrpcClient;
        this.cacheService = cacheService;
        this.categoryService = categoryService;
        this.sellerGrpcClient = sellerGrpcClient;
        this.hashtagService = hashtagService;
        this.productCascadeService = productCascadeService;
        this.sellerInfoAssembler = sellerInfoAssembler;
        this.buyerGrpcClient = buyerGrpcClient;
        this.productEventPublisher = productEventPublisher;
        this.productRevalidationService = productRevalidationService;
        this.mediaReferenceLinker = mediaReferenceLinker;
        this.certificationApplicationService = certificationApplicationService;
        this.storeExposureRepository = storeExposureRepository;
    }

    private boolean isStoreExposable(ProductEntity entity) {
        return storeExposureRepository.isExposable(entity.getStoreId());
    }

    private void revalidateProductAndSeller(Long productId, Long sellerId) {
        productRevalidationService.revalidateProductAndSeller(productId, sellerId);
    }

    private List<ProductCertificationApplicationService.CertificationInput> toCertificationInputs(
            List<io.github.will413028.hawkr.product.dto.request.CertificationDTO> certifications) {
        if (certifications == null) {
            return null;
        }
        List<ProductCertificationApplicationService.CertificationInput> inputs =
                new ArrayList<>(certifications.size());
        for (io.github.will413028.hawkr.product.dto.request.CertificationDTO cert : certifications) {
            if (cert == null) {
                continue;
            }
            inputs.add(new ProductCertificationApplicationService.CertificationInput(
                    cert.getName(), cert.getCertNo()));
        }
        return inputs;
    }

    private String certificationSourceOf(boolean delegated) {
        return delegated
                ? io.github.will413028.hawkr.common.utils.code.ProductCertificationSource.DELEGATED_ADMIN.value()
                : io.github.will413028.hawkr.common.utils.code.ProductCertificationSource.SELLER.value();
    }

    private void refreshCertificationProjection(ProductEntity entity) {
        productRepository.findByIdIncludingDeleted(entity.getId()).ifPresent(fresh -> {
            entity.setCertifications(fresh.getCertifications());
            entity.setVersion(fresh.getVersion());
        });
    }

    private void revalidateSeller(Long sellerId) {
        productRevalidationService.revalidateSeller(sellerId);
    }

    private void revalidateProduct(Long productId) {
        productRevalidationService.revalidateProduct(productId);
    }

    private static boolean crossesActiveBoundary(String oldStatus, String newStatus) {
        boolean wasActive = ProductStatus.ACTIVE.value().equals(oldStatus);
        boolean nowActive = ProductStatus.ACTIVE.value().equals(newStatus);
        return wasActive != nowActive;
    }

    private void detectAndPublishRestockOnStatusChange(ProductEntity entity, String oldStatus, String newStatus) {
        if (!ProductStatus.ACTIVE.value().equals(newStatus)) return;
        if (ProductStatus.ACTIVE.value().equals(oldStatus)) return;
        if (entity.getDeletedAt() != null) return;

        ProductEntity fresh = productRepository.findById(entity.getId()).orElse(null);
        if (fresh == null || fresh.getStockQty() == null || fresh.getStockQty() <= 0L) return;

        String objectKey = (fresh.getGallery() != null && !fresh.getGallery().isEmpty())
                ? fresh.getGallery().get(0).getObjectKey()
                : null;
        String imageKey = (objectKey == null || objectKey.isEmpty()) ? "" : objectKey;

        io.github.will413028.hawkr.product.mq.dto.ProductRestockPayload payload =
                new io.github.will413028.hawkr.product.mq.dto.ProductRestockPayload(
                        io.github.will413028.hawkr.common.obs.util.IdGenerator.uuidV4Lower(),
                        io.github.will413028.hawkr.common.utils.code.ProductEventType.PRODUCT_RESTOCK.value(),
                        String.valueOf(fresh.getId()),
                        fresh.getName(),
                        imageKey,
                        fresh.getStoreId(),
                        io.github.will413028.hawkr.common.utils.DateTimeUtils.formatIso8601(
                                io.github.will413028.hawkr.common.utils.DateTimeUtils.nowUtc()));
        productEventPublisher.publishRestockAfterCommit(payload);
    }

    @Transactional
    public ProductDetailDTO createProduct(CreateProductDTO dto) {
        return createProductWithWarnings(dto).detail();
    }

    @Transactional
    public io.github.will413028.hawkr.product.dto.response.ProductWriteOutcome createProductWithWarnings(CreateProductDTO dto) {
        String idempotencyKey = dto.getIdempotencyKey();

        if (idempotencyKey == null || idempotencyKey.isBlank()) {
            throw new IllegalArgumentException("idempotency_key 為必填欄位");
        }

        String requestHash = idempotencyService.calculateHash(dto);

        Optional<ProductDetailDTO> cached = idempotencyService.acquireLock(
                idempotencyKey,
                dto.getStoreId(),
                "CreateProduct",
                requestHash,
                ProductDetailDTO.class
        );
        if (cached.isPresent()) {
            log.info("idempotent", "返回先前結果", "key", idempotencyKey);
            return io.github.will413028.hawkr.product.dto.response.ProductWriteOutcome.of(cached.get(), List.of());
        }

        try {
            io.github.will413028.hawkr.product.domain.hashtag.HashtagInputValidator.requireHashtagSet(dto.getHashtags());
            validateDescriptionDtoTextBlocks(dto.getDescription());

            ProductEntity entity = productEntityConverter.toEntity(dto);

            if (ProductStatus.ACTIVE.value().equals(entity.getStatus())) {
                requireSellerCanManageProductsForActivation(dto.getStoreId());
            }

            Long categoryLv2 = categoryService.getParentId(entity.getCategory());
            if (categoryLv2 == null) {
                throw new IllegalArgumentException("分類 ID " + entity.getCategory() + " 無對應的第二層分類");
            }
            entity.setCategoryLv2(categoryLv2);

            Long categoryLv1 = categoryService.getLv1Id(categoryLv2);
            if (categoryLv1 == null) {
                throw new IllegalArgumentException("第二層分類 ID " + categoryLv2 + " 無對應的第一層分類");
            }
            entity.setCategoryLv1(categoryLv1);

            productRepository.insert(entity);
            Long productId = entity.getId();

            log.info("entityCreated", "商品主體已建立", "product_id", productId.toString());

            List<ProductEntity.GalleryItem> gallery = processImages(productId, dto.getImages());
            entity.setGallery(gallery);

            if (entity.getDescription() != null) {
                processDescriptionImages(productId, entity.getDescription());
            }

            if (dto.getSkus() != null) {
                for (ProductSkuDTO skuDTO : dto.getSkus()) {
                    CodeMetaValidator.requireValidValue(WeightUnit.class, skuDTO.getUnit(), "unit");
                    if (skuDTO.getPrice() == null || skuDTO.getPrice() <= 0) {
                        throw new IllegalArgumentException("商品價格 必須大於 0");
                    }
                    if (skuDTO.getSalePrice() != null) {
                        if (skuDTO.getSalePrice() <= 0) {
                            throw new IllegalArgumentException("特價 必須大於 0");
                        }
                        if (skuDTO.getSalePrice() >= skuDTO.getPrice()) {
                            throw new IllegalArgumentException("特價 必須低於原價");
                        }
                    }
                    if (skuDTO.getStockQty() != null && skuDTO.getStockQty() < 0) {
                        throw new IllegalArgumentException("庫存數量 不可為負數");
                    }
                    requirePositive(skuDTO.getWeight(), "商品重量");
                    requirePositive(skuDTO.getLengthCm(), "包裝長度");
                    requirePositive(skuDTO.getWidthCm(), "包裝寬度");
                    requirePositive(skuDTO.getHeightCm(), "包裝高度");
                }
            }

            List<ProductSkuEntity> skus = new ArrayList<>();
            if (dto.getSkus() != null && !dto.getSkus().isEmpty()) {
                for (ProductSkuDTO skuDTO : dto.getSkus()) {
                    ProductSkuEntity sku = productSkuConverter.toEntity(skuDTO, productId);
                    productSkuRepository.insert(sku);
                    skus.add(sku);
                }
            }

            updatePriceRange(entity, skus);

            entity.setStockQty(io.github.will413028.hawkr.product.service.helper.ProductAggregateRules.aggregateStock(skus));
            entity.setShippingMethods(io.github.will413028.hawkr.product.service.helper.ProductAggregateRules.mergeShippingMethods(skus));

            List<HashtagService.UpsertedHashtag> upserted = hashtagService.upsertHashtags(dto.getHashtags());
            boolean isActive = ProductStatus.ACTIVE.value().equals(entity.getStatus());
            hashtagService.applyProductHashtags(productId, upserted);

            enrichSearchableFields(entity, upserted, skus);

            requireInsertedRowWritten(productRepository.updateById(entity), productId);

            List<io.github.will413028.hawkr.product.dto.response.CertificationWarningDTO> certificationWarnings =
                    certificationApplicationService.syncFromProductWrite(
                            new ProductCertificationApplicationService.CertificationSyncCommand(
                                    productId,
                                    dto.getStoreId(),
                                    null,
                                    certificationSourceOf(dto.isDelegated()),
                                    false,
                                    toCertificationInputs(dto.getCertifications())));
            refreshCertificationProjection(entity);

            linkGalleryImages(productId, gallery, AssetReferenceType.PRODUCT.value());
            linkDescriptionImages(productId, entity.getDescription(), AssetReferenceType.PRODUCT_DESC.value());

            ProductDetailDTO result = productEntityConverter.toDetailDTO(entity, skus, isStoreExposable(entity));
            result.setHashtags(buildHashtagItemDTOs(productId));
            applyCategoryHierarchy(result, entity);

            idempotencyService.markSucceeded(idempotencyKey, dto.getStoreId(), result);

            cacheService.evictProductDetail(productId.toString());
            cacheService.evictProductListForWrite(dto.getStoreId());

            if (isActive) {
                revalidateProductAndSeller(productId, dto.getStoreId());
            } else {
                revalidateSeller(dto.getStoreId());
            }

            log.info("success", "商品建立成功，name=" + dto.getName(), "product_id", productId.toString());

            return io.github.will413028.hawkr.product.dto.response.ProductWriteOutcome.of(result, certificationWarnings);

        } catch (Exception e) {
            log.error("failed", "商品建立失敗，key=" + idempotencyKey + "，error=" + e.getMessage(), e);
            try {
                idempotencyService.markFailed(idempotencyKey, dto.getStoreId());
            } catch (Exception markFailedException) {
                log.error("markFailedError", "標記冪等失敗時出錯: " + markFailedException.getMessage());
            }
            throw e;
        }
    }

    @Transactional
    public ProductDetailDTO updateProduct(UpdateProductDTO dto) {
        return updateProductWithWarnings(dto).detail();
    }

    @Transactional
    public io.github.will413028.hawkr.product.dto.response.ProductWriteOutcome updateProductWithWarnings(UpdateProductDTO dto) {
        String idempotencyKey = dto.getIdempotencyKey();

        if (idempotencyKey == null || idempotencyKey.isBlank()) {
            throw new IllegalArgumentException("idempotency_key 為必填欄位");
        }

        String requestHash = idempotencyService.calculateHash(dto);

        Optional<ProductDetailDTO> cached = idempotencyService.acquireLock(
                idempotencyKey,
                dto.getStoreId(),
                "UpdateProduct",
                requestHash,
                ProductDetailDTO.class
        );
        if (cached.isPresent()) {
            log.info("idempotent", "返回先前結果", "key", idempotencyKey);
            return io.github.will413028.hawkr.product.dto.response.ProductWriteOutcome.of(cached.get(), List.of());
        }

        try {
            String productIdStr = dto.getProductId();
            if (productIdStr.contains("-")) {
                throw new IllegalArgumentException(
                    "product_id 必須為 TSID 數字字串格式 (例如: '123456789012345678')，不可使用 UUID 格式"
                );
            }

            Long productId;
            try {
                productId = Long.parseLong(productIdStr);
            } catch (NumberFormatException e) {
                throw new IllegalArgumentException(
                    "product_id 格式錯誤: '" + productIdStr + "'，必須為純數字字串"
                );
            }

            ProductEntity entity = productRepository.findByIdAndStoreId(productId, dto.getStoreId())
                    .orElseThrow(() -> new ProductNotFoundException(dto.getProductId()));

            requireExpectedVersion(entity, dto.getExpectedVersion());

            String currentStatus = entity.getStatus();
            if (!ProductStatus.DRAFT.value().equals(currentStatus)
                    && !ProductStatus.INACTIVE.value().equals(currentStatus)) {
                throw new ProductBusinessException(
                        GrpcResponseCode.PRODUCT_EDIT_REQUIRES_INACTIVE,
                        String.format(GrpcResponseCode.PRODUCT_EDIT_REQUIRES_INACTIVE.message(), currentStatus));
            }

            validateDescriptionDtoTextBlocks(dto.getDescription());
            if (dto.isUpdateHashtags()) {
                io.github.will413028.hawkr.product.domain.hashtag.HashtagInputValidator.requireHashtagSet(dto.getHashtags());
            }

            List<ProductEntity.GalleryItem> oldGallery = entity.getGallery() != null
                    ? new ArrayList<>(entity.getGallery()) : new ArrayList<>();
            ProductEntity.ProductDescription oldDescription = entity.getDescription();

            productEntityConverter.updateEntity(entity, dto);

            if (dto.getCategoryId() != null) {
                Long categoryLv2 = categoryService.getParentId(entity.getCategory());
                if (categoryLv2 == null) {
                    throw new IllegalArgumentException("分類 ID " + entity.getCategory() + " 無對應的第二層分類");
                }
                entity.setCategoryLv2(categoryLv2);

                Long categoryLv1 = categoryService.getLv1Id(categoryLv2);
                if (categoryLv1 == null) {
                    throw new IllegalArgumentException("第二層分類 ID " + categoryLv2 + " 無對應的第一層分類");
                }
                entity.setCategoryLv1(categoryLv1);
            }

            if (dto.getImages() != null) {
                List<ProductEntity.GalleryItem> newGallery = processImageUpdate(
                        productId,
                        oldGallery,
                        dto.getImages()
                );
                entity.setGallery(newGallery);
            }

            if (dto.getDescription() != null) {
                ProductEntity.ProductDescription newDescription = productEntityConverter.convertDescriptionToEntity(dto.getDescription());
                processDescriptionImageUpdate(productId, oldDescription, newDescription);
                entity.setDescription(newDescription);
            }

            if (dto.getSkus() != null) {
                for (ProductSkuDTO skuDTO : dto.getSkus()) {
                    CodeMetaValidator.validateValueIfPresent(WeightUnit.class, skuDTO.getUnit(), "unit");
                    if (skuDTO.getPrice() != null && skuDTO.getPrice() <= 0) {
                        throw new IllegalArgumentException("商品價格 必須大於 0");
                    }
                    if (skuDTO.getSalePrice() != null) {
                        if (skuDTO.getSalePrice() <= 0) {
                            throw new IllegalArgumentException("特價 必須大於 0");
                        }
                        if (skuDTO.getPrice() != null && skuDTO.getSalePrice() >= skuDTO.getPrice()) {
                            throw new IllegalArgumentException("特價 必須低於原價");
                        }
                    }
                    if (skuDTO.getStockQty() != null && skuDTO.getStockQty() < 0) {
                        throw new IllegalArgumentException("庫存數量 不可為負數");
                    }
                    requirePositive(skuDTO.getWeight(), "商品重量");
                    requirePositive(skuDTO.getLengthCm(), "包裝長度");
                    requirePositive(skuDTO.getWidthCm(), "包裝寬度");
                    requirePositive(skuDTO.getHeightCm(), "包裝高度");
                }
            }

            List<ProductSkuEntity> skus = updateSkus(productId, dto.getSkus());

            updatePriceRange(entity, skus);

            boolean skusProvided = dto.getSkus() != null && !dto.getSkus().isEmpty();
            long aggregatedStock = io.github.will413028.hawkr.product.service.helper.ProductAggregateRules.aggregateStock(skus);
            entity.setStockQty(skusProvided ? aggregatedStock : null);
            entity.setShippingMethods(io.github.will413028.hawkr.product.service.helper.ProductAggregateRules.mergeShippingMethods(skus));

            validateDescriptionTextBlocks(entity.getDescription());

            List<HashtagService.UpsertedHashtag> finalHashtagBindings;
            if (dto.isUpdateHashtags()) {
                List<HashtagService.UpsertedHashtag> upserted = hashtagService.upsertHashtags(dto.getHashtags());
                boolean isActive = ProductStatus.ACTIVE.value().equals(entity.getStatus());
                HashtagService.HashtagApplyResult applyResult =
                        hashtagService.applyProductHashtags(productId, upserted);
                finalHashtagBindings = applyResult.finalBindings();
            } else {
                List<HashtagService.HashtagDisplayItem> current = hashtagService.findHashtagsByProductId(productId);
                finalHashtagBindings = current.stream()
                        .map(h -> new HashtagService.UpsertedHashtag(null, h.canonicalName(), h.displayName()))
                        .toList();
            }

            enrichSearchableFields(entity, finalHashtagBindings, skus);

            long versionBeforeUpdate = currentVersion(entity);
            requireRowsAffected(productRepository.updateById(entity), productId);
            entity.setVersion(versionBeforeUpdate + 1);
            if (!skusProvided) {
                entity.setStockQty(aggregatedStock);
            }

            List<io.github.will413028.hawkr.product.dto.response.CertificationWarningDTO> certificationWarnings =
                    certificationApplicationService.syncFromProductWrite(
                            new ProductCertificationApplicationService.CertificationSyncCommand(
                                    productId,
                                    dto.getStoreId(),
                                    null,
                                    certificationSourceOf(dto.isDelegated()),
                                    dto.isUpdateCertifications(),
                                    toCertificationInputs(dto.getCertifications())));
            refreshCertificationProjection(entity);

            linkAndUnlinkGalleryImages(productId, oldGallery, entity.getGallery());
            linkAndUnlinkDescriptionImages(productId, oldDescription, entity.getDescription());

            ProductDetailDTO result = productEntityConverter.toDetailDTO(entity, skus, isStoreExposable(entity));
            result.setHashtags(buildHashtagItemDTOs(productId));
            applyCategoryHierarchy(result, entity);

            idempotencyService.markSucceeded(idempotencyKey, dto.getStoreId(), result);

            cacheService.evictProductDetail(productId.toString());
            cacheService.evictProductListForWrite(dto.getStoreId());

            revalidateProduct(productId);

            log.info("success", "商品更新成功", "product_id", productId.toString());

            return io.github.will413028.hawkr.product.dto.response.ProductWriteOutcome.of(result, certificationWarnings);

        } catch (Exception e) {
            idempotencyService.markFailed(idempotencyKey, dto.getStoreId());
            log.error("failed", "商品更新失敗，key=" + idempotencyKey + "，error=" + e.getMessage());
            throw e;
        }
    }

    public ProductDetailDTO getProduct(String productId, Long storeId) {
        return getProduct(productId, storeId, false);
    }

    public ProductDetailDTO getProduct(String productId, Long storeId, boolean requireOwnership) {
        Long id = Long.parseLong(productId);
        ProductEntity entity = productRepository.findById(id)
                .orElseThrow(() -> new ProductNotFoundException(productId));

        if (requireOwnership) {
            DelegationContextValidator.requireResourceOwned(
                    entity.getStoreId() != null ? entity.getStoreId() : 0L,
                    storeId != null ? storeId : 0L);
        }

        String status = entity.getStatus();
        boolean isOwner = storeId != null && storeId > 0 && storeId.equals(entity.getStoreId());
        boolean isActive = ProductStatus.ACTIVE.value().equals(status);

        if (entity.getSellerDeletedAt() != null && isOwner && !isActive) {
            throw new ProductNotFoundException(productId);
        }

        boolean isAllowedForOwner = ProductStatus.DRAFT.value().equals(status)
                || ProductStatus.PENDING_REVIEW.value().equals(status)
                || ProductStatus.INACTIVE.value().equals(status)
                || isActive;

        if (!isActive && !isOwner) {
            log.warn("accessDenied", "非 store_id owner 無法查看非上架商品，product_id=" + productId + "，status=" + status);
            throw new ProductAccessDeniedException(productId, "商品不存在或無權存取");
        }

        if (isOwner && !isAllowedForOwner) {
            log.warn("accessDenied", "store_id owner 無法查看此狀態的商品，product_id=" + productId + "，status=" + status);
            throw new ProductAccessDeniedException(productId, "商品不存在或無權存取");
        }

        List<ProductSkuEntity> skus = productSkuRepository.findByProductId(id);

        ProductDetailDTO result = productEntityConverter.toDetailDTO(entity, skus, isStoreExposable(entity));

        if (entity.getCategory() != null) {
            CategoryHierarchyDTO hierarchy = categoryService.getCategoryHierarchy(
                    entity.getCategory(), entity.getCategoryLv2());
            if (hierarchy != null) {
                result.setCategoryName(hierarchy.getLv3Name());
                result.setCategoryLv3Id(hierarchy.getLv3Id());
                result.setCategoryLv3Name(hierarchy.getLv3Name());
                result.setCategoryLv2Id(hierarchy.getLv2Id());
                result.setCategoryLv2Name(hierarchy.getLv2Name());
                result.setCategoryLv1Id(hierarchy.getLv1Id());
                result.setCategoryLv1Name(hierarchy.getLv1Name());
            }
        }

        SellerInfoDTO sellerInfo = buildSellerInfo(entity.getStoreId());
        result.setSeller(sellerInfo);

        result.setReviews(new ArrayList<>());

        result.setHashtags(buildHashtagItemDTOs(id));

        log.info("success", "查詢商品成功，product_id=" + productId + "，store_id=" + storeId);

        return result;
    }

    private void applyCategoryHierarchy(ProductDetailDTO result, ProductEntity entity) {
        if (entity.getCategory() == null) {
            return;
        }
        CategoryHierarchyDTO hierarchy = categoryService.getCategoryHierarchy(
                entity.getCategory(), entity.getCategoryLv2());
        if (hierarchy == null) {
            return;
        }
        result.setCategoryName(hierarchy.getLv3Name());
        result.setCategoryLv3Id(hierarchy.getLv3Id());
        result.setCategoryLv3Name(hierarchy.getLv3Name());
        result.setCategoryLv2Id(hierarchy.getLv2Id());
        result.setCategoryLv2Name(hierarchy.getLv2Name());
        result.setCategoryLv1Id(hierarchy.getLv1Id());
        result.setCategoryLv1Name(hierarchy.getLv1Name());
    }

    public ProductDetailDTO getProductForAdmin(String productId) {
        Long id = Long.parseLong(productId);
        ProductEntity entity = productRepository.findById(id)
                .orElseThrow(() -> new ProductNotFoundException(productId));

        List<ProductSkuEntity> skus = productSkuRepository.findByProductId(id);

        ProductDetailDTO result = productEntityConverter.toDetailDTO(entity, skus, isStoreExposable(entity));

        if (entity.getCategory() != null) {
            CategoryHierarchyDTO hierarchy = categoryService.getCategoryHierarchy(
                    entity.getCategory(), entity.getCategoryLv2());
            if (hierarchy != null) {
                result.setCategoryName(hierarchy.getLv3Name());
                result.setCategoryLv3Id(hierarchy.getLv3Id());
                result.setCategoryLv3Name(hierarchy.getLv3Name());
                result.setCategoryLv2Id(hierarchy.getLv2Id());
                result.setCategoryLv2Name(hierarchy.getLv2Name());
                result.setCategoryLv1Id(hierarchy.getLv1Id());
                result.setCategoryLv1Name(hierarchy.getLv1Name());
            }
        }

        SellerInfoDTO sellerInfo = SellerInfoDTO.builder()
                .storeId(entity.getStoreId())
                .build();
        result.setSeller(sellerInfo);

        result.setReviews(new ArrayList<>());

        result.setHashtags(buildHashtagItemDTOs(id));

        log.info("success", "管理員查詢商品成功，product_id=" + productId);

        return result;
    }

    public ProductDetailDTO getPublicProduct(String productId) {
        Long id = Long.parseLong(productId);
        Optional<ProductEntity> found = productRepository.findByIdIncludingDeleted(id);
        if (found.isEmpty()) {
            throw new ProductPublicNotFoundException(
                    productId, io.github.will413028.hawkr.common.utils.code.GrpcResponseCode.PRODUCT_NOT_FOUND);
        }
        ProductEntity entity = found.get();

        var publicationState = io.github.will413028.hawkr.product.domain.ProductPublicationPolicy.deriveState(
                entity.getFirstPublishedAt(), entity.getStatus(),
                entity.getDeletedAt(), entity.getSellerDeletedAt(), isStoreExposable(entity));
        io.github.will413028.hawkr.product.domain.ProductPublicVisibilityPolicy
                .notFoundCode(true, publicationState)
                .ifPresent(code -> { throw new ProductPublicNotFoundException(productId, code); });

        Long storeId = entity.getStoreId();
        Optional<ProductDetailDTO> cached = cacheService.getProductDetail(productId);
        if (cached.isPresent()) {
            return cached.get();
        }

        List<ProductSkuEntity> skus = productSkuRepository.findByProductId(id);

        ProductDetailDTO result = productEntityConverter.toDetailDTO(entity, skus, isStoreExposable(entity));

        if (entity.getCategory() != null) {
            CategoryHierarchyDTO hierarchy = categoryService.getCategoryHierarchy(entity.getCategory(), entity.getCategoryLv2());
            if (hierarchy != null) {
                result.setCategoryName(hierarchy.getLv3Name());
                result.setCategoryLv3Id(hierarchy.getLv3Id());
                result.setCategoryLv3Name(hierarchy.getLv3Name());
                result.setCategoryLv2Id(hierarchy.getLv2Id());
                result.setCategoryLv2Name(hierarchy.getLv2Name());
                result.setCategoryLv1Id(hierarchy.getLv1Id());
                result.setCategoryLv1Name(hierarchy.getLv1Name());
            }
        }

        SellerInfoDTO sellerInfo = buildSellerInfo(entity.getStoreId());
        result.setSeller(sellerInfo);

        result.setReviews(new ArrayList<>());

        result.setHashtags(buildHashtagItemDTOs(id));

        cacheService.cacheProductDetail(productId, result);

        log.info("success", "公開查詢商品成功，product_id=" + productId);

        return result;
    }

    public ProductListResultDTO getProductList(ProductQueryDTO query) {
        if (query.getDeliveryTempFilter() != null) {
            for (String v : query.getDeliveryTempFilter()) {
                io.github.will413028.hawkr.common.utils.code.CodeMetaValidator.requireValidValue(
                        io.github.will413028.hawkr.common.utils.code.ShippingTemperature.class,
                        v, "delivery_temp_filter");
            }
        }

        if (query.getSellerCityCode() != null && !query.getSellerCityCode().isBlank()) {
            List<Long> cityStoreIds = sellerGrpcClient.listPublicStoreIdsByCityCode(query.getSellerCityCode());
            List<Long> intersected = io.github.will413028.hawkr.product.domain.ProductSellerCityFilterPolicy
                    .intersect(query.getStoreIds(), cityStoreIds);
            if (intersected.isEmpty()) {
                return emptyResult(query);
            }
            query.setStoreIds(intersected);
        }

        if (query.isFollowedProductOnly()) {
            Long viewerId = query.getViewerBuyerId();
            if (viewerId == null || viewerId <= 0) {
                throw new IllegalArgumentException("followed_product_only requires login");
            }
            List<Long> favoritedIds = buyerGrpcClient.listFavoritedProductIds(viewerId);
            if (favoritedIds == null || favoritedIds.isEmpty()) {
                log.info("followedProductOnly.emptyFavorites",
                        "followed_product_only=true 但無收藏，回空 list",
                        "viewer_buyer_id", String.valueOf(viewerId));
                return emptyResult(query);
            }
            if (favoritedIds.size() > 5000) {
                log.warn("followedProductOnly.truncate",
                        "favorited ids 超過 5000，截斷 viewer_buyer_id=" + viewerId
                                + ", size=" + favoritedIds.size());
                favoritedIds = favoritedIds.subList(0, 5000);
            }
            query.setFollowedProductIds(favoritedIds);
        }

        if (query.isFollowedSellerOnly()) {
            Long viewerId = query.getViewerBuyerId();
            if (viewerId == null || viewerId <= 0) {
                throw new IllegalArgumentException("followed_seller_only requires login");
            }
            List<Long> subscribedSellerIds = buyerGrpcClient.listSubscribedSellerIds(viewerId);
            if (subscribedSellerIds == null || subscribedSellerIds.isEmpty()) {
                log.info("followedSellerOnly.emptySubscriptions",
                        "followed_seller_only=true 但無追蹤賣家，回空 list",
                        "viewer_buyer_id", String.valueOf(viewerId));
                return emptyResult(query);
            }
            if (subscribedSellerIds.size() > 1000) {
                log.warn("followedSellerOnly.truncate",
                        "subscribed seller ids 超過 1000，截斷 viewer_buyer_id=" + viewerId
                                + ", size=" + subscribedSellerIds.size());
                subscribedSellerIds = subscribedSellerIds.subList(0, 1000);
            }
            List<Long> existing = query.getStoreIds();
            if (existing != null && !existing.isEmpty()) {
                java.util.Set<Long> intersect = new java.util.HashSet<>(existing);
                intersect.retainAll(subscribedSellerIds);
                if (intersect.isEmpty()) {
                    log.info("followedSellerOnly.emptyIntersect",
                            "followed_seller_only ∩ store_ids 為空，回空 list",
                            "viewer_buyer_id", String.valueOf(viewerId));
                    return emptyResult(query);
                }
                query.setStoreIds(new java.util.ArrayList<>(intersect));
            } else {
                query.setStoreIds(subscribedSellerIds);
            }
        }

        String effectiveStatus = query.getStatus();

        String cacheKey = cacheService.generateListCacheKey(query);

        Optional<ProductListResultDTO> cached = cacheService.getProductList(cacheKey);
        if (cached.isPresent()) {
            log.info("cacheHit", "列表快取命中", "cache_key", cacheKey);
            return cached.get();
        }

        List<Long> categoryLv1Ids = null;
        List<Long> categoryLv2Ids = null;
        List<Long> categoryLv3Ids = null;
        List<Long> categoryIds = query.getCategoryIds();
        if (categoryIds != null && !categoryIds.isEmpty()) {
            categoryLv1Ids = new java.util.ArrayList<>();
            categoryLv2Ids = new java.util.ArrayList<>();
            categoryLv3Ids = new java.util.ArrayList<>();
            for (Long cid : categoryIds) {
                int lvl = categoryService.detectCategoryLevel(cid);
                if (lvl == -1) {
                    throw new IllegalArgumentException("分類 ID " + cid + " 不存在");
                }
                switch (lvl) {
                    case 1 -> categoryLv1Ids.add(cid);
                    case 2 -> categoryLv2Ids.add(cid);
                    case 3 -> categoryLv3Ids.add(cid);
                    default -> throw new IllegalArgumentException("分類 ID " + cid + " 層級異常: " + lvl);
                }
            }
            if (categoryLv1Ids.isEmpty()) categoryLv1Ids = null;
            if (categoryLv2Ids.isEmpty()) categoryLv2Ids = null;
            if (categoryLv3Ids.isEmpty()) categoryLv3Ids = null;
        }

        com.baomidou.mybatisplus.extension.plugins.pagination.Page<ProductEntity> page =
                new com.baomidou.mybatisplus.extension.plugins.pagination.Page<>(
                        query.getPage(),
                        query.getPageSize()
                );

        Long ownerFilter = query.getStoreId() != null ? query.getStoreId() : query.getOwnerStoreId();

        boolean excludeSellerDeleted = query.getStoreId() == null && query.getOwnerStoreId() != null;

        List<String> tokens = io.github.will413028.hawkr.product.domain.text.KeywordTokenizer.tokenize(query.getKeyword());

        List<String> canonicalHashtags = hashtagService.normalizeForFilter(query.getHashtags());

        com.baomidou.mybatisplus.core.metadata.IPage<ProductEntity> result = productRepository.findPageByCondition(
                page,
                ownerFilter,
                categoryLv1Ids,
                categoryLv2Ids,
                categoryLv3Ids,
                effectiveStatus,
                tokens,
                canonicalHashtags,
                query.isHashtagMatchAll(),
                canonicalHashtags.size(),
                query.getSort(),
                query.getDeliveryTempFilter(),
                query.getCertificationTypes(),
                query.getPriceMinFilter(),
                query.getPriceMaxFilter(),
                query.getStoreIds(),
                query.getFollowedProductIds(),
                excludeSellerDeleted,
                query.isPublicApi()
        );

        List<ProductListItemDTO> items = result.getRecords().stream()
                .map(productEntityConverter::toListItemDTO)
                .collect(Collectors.toList());

        Set<Long> categoryIdsForName = items.stream()
                .map(ProductListItemDTO::getCategoryId)
                .filter(Objects::nonNull)
                .collect(Collectors.toSet());
        if (!categoryIdsForName.isEmpty()) {
            Map<Long, String> categoryNames = categoryService.getCategoryNames(categoryIdsForName);
            for (ProductListItemDTO item : items) {
                if (item.getCategoryId() != null) {
                    item.setCategoryName(categoryNames.get(item.getCategoryId()));
                }
            }
        }

        if (query.isPublicApi()) {
            Set<Long> storeIds = items.stream()
                    .map(ProductListItemDTO::getStoreId)
                    .filter(Objects::nonNull)
                    .collect(Collectors.toSet());
            if (!storeIds.isEmpty()) {
                Map<Long, SellerMeta> sellerMetas = sellerGrpcClient.batchGetSellerMetas(storeIds);
                for (ProductListItemDTO item : items) {
                    if (item.getStoreId() != null) {
                        SellerMeta meta = sellerMetas.get(item.getStoreId());
                        item.setSeller(sellerInfoAssembler.from(item.getStoreId(), meta));
                    }
                }
            }
        }

        List<Long> productIds = items.stream()
                .map(item -> {
                    try { return Long.parseLong(item.getId()); }
                    catch (NumberFormatException e) { return null; }
                })
                .filter(Objects::nonNull)
                .collect(Collectors.toList());
        if (!productIds.isEmpty()) {
            List<SkuNameProjection> skuRows = productSkuRepository.findSkuNames(productIds);
            Map<Long, List<String>> skuNameMap = skuRows.stream()
                    .filter(s -> s.skuName() != null && !s.skuName().isEmpty())
                    .collect(Collectors.groupingBy(
                            SkuNameProjection::productId,
                            Collectors.mapping(SkuNameProjection::skuName, Collectors.toList())
                    ));
            for (ProductListItemDTO item : items) {
                try {
                    Long pid = Long.parseLong(item.getId());
                    item.setSkuNames(skuNameMap.getOrDefault(pid, List.of()));
                } catch (NumberFormatException ignored) {
                }
            }
        }

        if (!productIds.isEmpty()) {
            Map<Long, List<HashtagService.HashtagDisplayItem>> hashtagMap =
                    hashtagService.findHashtagsByProductIds(productIds);
            for (ProductListItemDTO item : items) {
                try {
                    Long pid = Long.parseLong(item.getId());
                    List<HashtagService.HashtagDisplayItem> hs = hashtagMap.getOrDefault(pid, List.of());
                    if (hs.isEmpty()) {
                        item.setHashtags(List.of());
                    } else {
                        item.setHashtags(hs.stream()
                                .map(h -> io.github.will413028.hawkr.product.dto.response.HashtagItemDTO.builder()
                                        .name(h.canonicalName())
                                        .displayName(h.displayName())
                                        .productCount(h.productCount())
                                        .build())
                                .toList());
                    }
                } catch (NumberFormatException ignored) {
                }
            }
        }

        ProductListResultDTO listResult = ProductListResultDTO.builder()
                .products(items)
                .total(result.getTotal())
                .page(query.getPage())
                .pageSize(query.getPageSize())
                .build();

        cacheService.cacheProductList(cacheKey, listResult);

        log.info("success", "查詢商品列表成功，total=" + result.getTotal() + "，page=" + query.getPage());

        return listResult;
    }

    private ProductListResultDTO emptyResult(ProductQueryDTO query) {
        return ProductListResultDTO.builder()
                .products(List.of())
                .total(0L)
                .page(query.getPage())
                .pageSize(query.getPageSize())
                .build();
    }

    @Transactional
    public ProductDetailDTO updateProductStatus(String productId, String status) {
        boolean validStatus = false;
        for (ProductStatus ps : ProductStatus.values()) {
            if (ps.value().equals(status)) {
                validStatus = true;
                break;
            }
        }
        if (!validStatus) {
            throw new IllegalArgumentException("無效的商品狀態碼: " + status);
        }

        Long id = Long.parseLong(productId);
        ProductEntity entity = productRepository.findById(id)
                .orElseThrow(() -> new ProductNotFoundException(productId));

        if (entity.getSellerDeletedAt() != null
                && ProductStatus.ACTIVE.value().equals(status)) {
            throw new ProductBusinessException(
                    GrpcResponseCode.INVALID_STATUS, "該商品所屬賣家已刪除，不可重新上架");
        }

        String oldStatus = entity.getStatus();
        entity.setFirstPublishedAt(io.github.will413028.hawkr.product.domain.ProductPublicationPolicy.firstPublishedAtOnActivation(
                entity.getFirstPublishedAt(), status, java.time.LocalDateTime.now()));
        entity.setStatus(status);
        long versionBeforeUpdate = currentVersion(entity);
        requireAdminCasHit(productRepository.updateById(entity), id);
        entity.setVersion(versionBeforeUpdate + 1);

        detectAndPublishRestockOnStatusChange(entity, oldStatus, status);

        cacheService.evictProductDetail(productId);
        cacheService.evictProductListForWrite(entity.getStoreId());

        List<ProductSkuEntity> skus = productSkuRepository.findByProductId(id);
        ProductDetailDTO result = productEntityConverter.toDetailDTO(entity, skus, isStoreExposable(entity));
        result.setHashtags(buildHashtagItemDTOs(id));

        applyCategoryHierarchy(result, entity);

        if (crossesActiveBoundary(oldStatus, status)) {
            revalidateProductAndSeller(entity.getId(), entity.getStoreId());
        } else {
            revalidateProduct(entity.getId());
        }

        log.info("statusUpdated", "管理員更新商品狀態，product_id=" + productId
                + "，old=" + oldStatus + "，new=" + status);

        return result;
    }

    @Transactional(propagation = org.springframework.transaction.annotation.Propagation.REQUIRED)
    public int reflowSearchableForProductIds(List<Long> productIds) {
        if (productIds == null || productIds.isEmpty()) return 0;
        int updated = 0;
        for (Long pid : productIds) {
            if (reflowOneSearchable(pid)) {
                updated++;
            }
        }
        return updated;
    }

    private boolean reflowOneSearchable(Long pid) {
        for (int attempt = 1; attempt <= REFLOW_CAS_ATTEMPTS; attempt++) {
            ProductEntity entity = productRepository.findById(pid).orElse(null);
            if (entity == null) return false;

            List<HashtagService.HashtagDisplayItem> hashtags = hashtagService.findHashtagsByProductId(pid);
            List<HashtagService.UpsertedHashtag> hashtagInputs = hashtags.stream()
                    .map(h -> new HashtagService.UpsertedHashtag(null, h.canonicalName(), h.displayName()))
                    .toList();

            List<ProductSkuEntity> skus = productSkuRepository.findByProductId(pid);

            enrichSearchableFields(entity, hashtagInputs, skus);

            if (productRepository.updateById(entity) > 0) {
                return true;
            }
            log.warn("reflowCasMiss",
                    "reflow 樂觀鎖 CAS 未命中，attempt=" + attempt + "，product_id=" + pid);
        }
        throw new ProductBusinessException(GrpcResponseCode.DELEGATION_RESOURCE_VERSION_CONFLICT);
    }

    private List<io.github.will413028.hawkr.product.dto.response.HashtagItemDTO> buildHashtagItemDTOs(Long productId) {
        List<HashtagService.HashtagDisplayItem> items = hashtagService.findHashtagsByProductId(productId);
        if (items.isEmpty()) return List.of();
        return items.stream()
                .map(h -> io.github.will413028.hawkr.product.dto.response.HashtagItemDTO.builder()
                        .name(h.canonicalName())
                        .displayName(h.displayName())
                        .productCount(h.productCount())
                        .build())
                .toList();
    }

    @Transactional
    public ProductDetailDTO updateSellerProductStatus(String productId, Long storeId, String status) {
        return updateSellerProductStatus(productId, storeId, status, null);
    }

    @Transactional
    public ProductDetailDTO updateSellerProductStatus(String productId, Long storeId, String status,
                                                      String expectedVersion) {
        if (!ProductStatus.isValidValue(status)) {
            throw new IllegalArgumentException("無效的商品狀態碼: " + status);
        }

        Long id = Long.parseLong(productId);
        ProductEntity entity = productRepository.findByIdAndStoreId(id, storeId)
                .orElseThrow(() -> new ProductNotFoundException(productId));

        requireExpectedVersion(entity, expectedVersion);

        String oldStatus = entity.getStatus();
        validateSellerStatusTransition(oldStatus, status);

        if (ProductStatus.ACTIVE.value().equals(status)) {
            requireSellerCanManageProductsForActivation(storeId);
        }

        entity.setStatus(status);
        entity.setFirstPublishedAt(io.github.will413028.hawkr.product.domain.ProductPublicationPolicy.firstPublishedAtOnActivation(
                entity.getFirstPublishedAt(), status, java.time.LocalDateTime.now()));
        entity.setUpdatedBy(storeId);
        long versionBeforeUpdate = currentVersion(entity);
        requireRowsAffected(productRepository.updateById(entity), id);
        entity.setVersion(versionBeforeUpdate + 1);

        detectAndPublishRestockOnStatusChange(entity, oldStatus, status);

        cacheService.evictProductDetail(productId);
        cacheService.evictProductListForWrite(entity.getStoreId());

        List<ProductSkuEntity> skus = productSkuRepository.findByProductId(id);
        ProductDetailDTO result = productEntityConverter.toDetailDTO(entity, skus, isStoreExposable(entity));
        result.setHashtags(buildHashtagItemDTOs(id));

        applyCategoryHierarchy(result, entity);

        if (crossesActiveBoundary(oldStatus, status)) {
            revalidateProductAndSeller(entity.getId(), storeId);
        } else {
            revalidateProduct(entity.getId());
        }

        log.info("sellerStatusUpdated", "賣家更新商品狀態，product_id=" + productId
                + "，old=" + oldStatus + "，new=" + status
                + "，store_id=" + storeId);

        return result;
    }

    public List<ProductSnapshotDTO> getProductSnapshotsForDelegation(Long storeId, List<String> productIds) {
        return getProductSnapshotsForDelegation(storeId, productIds, false);
    }

    public List<ProductSnapshotDTO> getProductSnapshotsForDelegation(
            Long storeId, List<String> productIds, boolean withDetail) {
        List<ProductSnapshotDTO> results = new ArrayList<>(productIds.size());
        for (String productIdStr : productIds) {
            ProductSnapshotDTO.ProductSnapshotDTOBuilder builder =
                    ProductSnapshotDTO.builder().productId(productIdStr).found(false);
            Long id;
            try {
                id = Long.parseLong(productIdStr);
            } catch (NumberFormatException e) {
                results.add(builder.build());
                continue;
            }
            productRepository.findByIdAndStoreId(id, storeId).ifPresent(entity -> {
                builder.found(true)
                        .version(currentVersion(entity))
                        .status(entity.getStatus())
                        .name(entity.getName());
                if (withDetail) {
                    builder.detail(buildDelegationSnapshotDetail(entity));
                }
            });
            results.add(builder.build());
        }
        return results;
    }

    private ProductDetailDTO buildDelegationSnapshotDetail(ProductEntity entity) {
        List<ProductSkuEntity> skus = productSkuRepository.findByProductId(entity.getId());
        ProductDetailDTO detail = productEntityConverter.toDetailDTO(entity, skus, isStoreExposable(entity));
        detail.setHashtags(buildHashtagItemDTOs(entity.getId()));
        applyCategoryHierarchy(detail, entity);
        return detail;
    }

    private void requireExpectedVersion(ProductEntity entity, String expectedVersion) {
        if (expectedVersion == null || expectedVersion.isBlank()) {
            return;
        }
        long expected;
        try {
            expected = Long.parseLong(expectedVersion.trim());
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException("expected_version 必須為數字字串: " + expectedVersion);
        }
        if (expected != currentVersion(entity)) {
            throw new DelegationDeniedException(GrpcResponseCode.DELEGATION_RESOURCE_VERSION_CONFLICT);
        }
    }

    private void requireRowsAffected(int rows, Long productId) {
        if (rows == 0) {
            log.warn("versionConflict", "樂觀鎖 CAS 未命中，product_id=" + productId);
            throw new DelegationDeniedException(GrpcResponseCode.DELEGATION_RESOURCE_VERSION_CONFLICT);
        }
    }

    private void requireAdminCasHit(int rows, Long productId) {
        if (rows == 0) {
            log.warn("versionConflict", "樂觀鎖 CAS 未命中（admin 路徑），product_id=" + productId);
            throw new ProductBusinessException(GrpcResponseCode.DELEGATION_RESOURCE_VERSION_CONFLICT);
        }
    }

    private void applySkuExpectedVersion(ProductSkuEntity entity, String expectedVersion) {
        if (expectedVersion == null || expectedVersion.isBlank()) {
            return;
        }
        try {
            entity.setVersion(Long.parseLong(expectedVersion.trim()));
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException("sku expected_version 必須為數字字串: " + expectedVersion);
        }
    }

    private void requireSkuCasHit(int rows, Long skuId) {
        if (rows == 0) {
            log.warn("skuVersionConflict", "SKU 樂觀鎖 CAS 未命中，sku_id=" + skuId);
            throw new DelegationDeniedException(GrpcResponseCode.DELEGATION_RESOURCE_VERSION_CONFLICT);
        }
    }

    private void requireInsertedRowWritten(int rows, Long productId) {
        if (rows == 0) {
            throw new IllegalStateException("商品建立後補寫影響 0 列，product_id=" + productId);
        }
    }

    private long currentVersion(ProductEntity entity) {
        return entity.getVersion() != null ? entity.getVersion() : 0L;
    }

    private void validateSellerStatusTransition(String fromStatus, String toStatus) {
        if (ProductStatus.PENDING_REVIEW.value().equals(fromStatus)) {
            throw new IllegalArgumentException("審核中的商品僅管理員可操作");
        }

        boolean allowed = false;
        if (ProductStatus.DRAFT.value().equals(fromStatus) && ProductStatus.ACTIVE.value().equals(toStatus)) {
            allowed = true;
        } else if (ProductStatus.ACTIVE.value().equals(fromStatus) && ProductStatus.INACTIVE.value().equals(toStatus)) {
            allowed = true;
        } else if (ProductStatus.INACTIVE.value().equals(fromStatus) && ProductStatus.ACTIVE.value().equals(toStatus)) {
            allowed = true;
        }

        if (!allowed) {
            throw new IllegalArgumentException(
                    "不允許的狀態轉換: " + fromStatus + " → " + toStatus);
        }
    }

    private void requireSellerCanManageProductsForActivation(Long storeId) {
        SellerMeta sellerMeta;
        try {
            sellerMeta = sellerGrpcClient.getSellerMetaOrThrow(storeId);
        } catch (Exception e) {
            log.error("requireSellerCanManageProductsForActivation.queryFailed",
                    "SellerMeta 查詢失敗，fail-closed 擋下 ACTIVE transition: " + e.getMessage(), e);
            throw new ProductBusinessException(GrpcResponseCode.SERVICE_UNAVAILABLE, "賣家狀態查詢失敗，請稍後再試");
        }
        if (!sellerMeta.getCanManageProducts()) {
            throw new ProductBusinessException(GrpcResponseCode.SELLER_SUSPENDED_OPERATION_BLOCKED);
        }
    }

    void requireSellerCanManageProductsForActivationForTest(Long storeId) {
        requireSellerCanManageProductsForActivation(storeId);
    }

    private List<ProductEntity.GalleryItem> processImages(Long productId, List<ProductImageDTO> images) {
        if (images == null || images.isEmpty()) {
            return new ArrayList<>();
        }

        List<String> stagedTokens = images.stream()
                .filter(img -> img.getStagedToken() != null && !img.getStagedToken().isEmpty())
                .map(ProductImageDTO::getStagedToken)
                .collect(Collectors.toList());

        if (stagedTokens.isEmpty()) {
            return new ArrayList<>();
        }

        List<MediaGrpcClient.FinalizedImage> finalized =
                mediaGrpcClient.finalizeImages(stagedTokens, AssetReferenceType.PRODUCT.value());

        Map<String, MediaGrpcClient.FinalizedImage> tokenToFinalized = finalized.stream()
                .collect(Collectors.toMap(MediaGrpcClient.FinalizedImage::getStagedToken, f -> f, (a, b) -> a));

        List<ProductEntity.GalleryItem> result = new ArrayList<>();
        for (ProductImageDTO img : images) {
            if (img.getStagedToken() == null || img.getStagedToken().isEmpty()) {
                continue;
            }
            MediaGrpcClient.FinalizedImage f = tokenToFinalized.get(img.getStagedToken());
            if (f == null) {
                continue;
            }
            ProductEntity.GalleryItem item = new ProductEntity.GalleryItem();
            item.setAssetId(f.getAssetId());
            item.setObjectKey(f.getObjectKey());
            result.add(item);
        }
        return result;
    }

    private List<ProductEntity.GalleryItem> processImageUpdate(
            Long productId,
            List<ProductEntity.GalleryItem> existingGallery,
            List<ProductImageDTO> newImages
    ) {
        List<String> stagedTokens = newImages.stream()
                .filter(img -> img.getStagedToken() != null && !img.getStagedToken().isEmpty())
                .map(ProductImageDTO::getStagedToken)
                .collect(Collectors.toList());

        List<MediaGrpcClient.FinalizedImage> newFinalized = new ArrayList<>();
        if (!stagedTokens.isEmpty()) {
            newFinalized = mediaGrpcClient.finalizeImages(stagedTokens, AssetReferenceType.PRODUCT.value());
        }

        Map<String, MediaGrpcClient.FinalizedImage> tokenToFinalized = newFinalized.stream()
                .collect(Collectors.toMap(MediaGrpcClient.FinalizedImage::getStagedToken, f -> f, (a, b) -> a));

        List<ProductEntity.GalleryItem> result = new ArrayList<>();
        for (ProductImageDTO img : newImages) {
            if (img.getAssetId() != null && !img.getAssetId().isEmpty()) {
                if (existingGallery != null) {
                    existingGallery.stream()
                            .filter(g -> g.getAssetId() != null && g.getAssetId().equals(img.getAssetId()))
                            .findFirst()
                            .ifPresent(result::add);
                }
            } else if (img.getStagedToken() != null && !img.getStagedToken().isEmpty()) {
                MediaGrpcClient.FinalizedImage finalized = tokenToFinalized.get(img.getStagedToken());
                if (finalized != null) {
                    ProductEntity.GalleryItem item = new ProductEntity.GalleryItem();
                    item.setAssetId(finalized.getAssetId());
                    item.setObjectKey(finalized.getObjectKey());
                    result.add(item);
                }
            }
        }

        return result;
    }

    private void requirePositive(BigDecimal value, String fieldName) {
        if (value == null || value.compareTo(BigDecimal.ZERO) <= 0) {
            throw new IllegalArgumentException(fieldName + " 必須大於 0");
        }
    }

    private List<ProductSkuEntity> updateSkus(Long productId, List<ProductSkuDTO> skuDTOs) {
        List<ProductSkuEntity> existingSkus = productSkuRepository.findByProductId(productId);
        Map<String, ProductSkuEntity> existingMap = existingSkus.stream()
                .collect(Collectors.toMap(s -> s.getId().toString(), s -> s));

        List<ProductSkuEntity> resultSkus = new ArrayList<>();

        if (skuDTOs == null || skuDTOs.isEmpty()) {
            return existingSkus;
        }

        for (ProductSkuDTO skuDTO : skuDTOs) {
            String skuId = skuDTO.getId();
            if (skuId != null && !skuId.isEmpty() && !existingMap.containsKey(skuId)) {
                throw new ProductBusinessException(
                        GrpcResponseCode.PRODUCT_SKU_NOT_FOUND,
                        String.format(GrpcResponseCode.PRODUCT_SKU_NOT_FOUND.message(), skuId));
            }
        }

        Set<String> keepIds = new HashSet<>();

        for (ProductSkuDTO skuDTO : skuDTOs) {
            if (skuDTO.getId() != null && !skuDTO.getId().isEmpty()) {
                ProductSkuEntity existing = existingMap.get(skuDTO.getId());
                productSkuConverter.updateEntity(existing, skuDTO);
                applySkuExpectedVersion(existing, skuDTO.getExpectedVersion());
                Long versionBeforeUpdate = existing.getVersion();
                requireSkuCasHit(productSkuRepository.updateById(existing), existing.getId());
                if (versionBeforeUpdate != null) {
                    existing.setVersion(versionBeforeUpdate + 1);
                }
                resultSkus.add(existing);
                keepIds.add(skuDTO.getId());
            } else {
                ProductSkuEntity newSku = productSkuConverter.toEntity(skuDTO, productId);
                productSkuRepository.insert(newSku);
                resultSkus.add(newSku);
            }
        }

        List<Long> deleteIds = existingSkus.stream()
                .filter(s -> !keepIds.contains(s.getId().toString()))
                .map(ProductSkuEntity::getId)
                .collect(Collectors.toList());

        if (!deleteIds.isEmpty()) {
            productSkuRepository.deleteByIdIn(deleteIds);
        }

        return resultSkus;
    }

    private void updatePriceRange(ProductEntity entity, List<ProductSkuEntity> skus) {
        if (skus == null || skus.isEmpty()) {
            entity.setPriceMin(null);
            entity.setPriceMax(null);
            entity.setListPriceMin(null);
            entity.setListPriceMax(null);
            entity.setSalePriceMin(null);
            entity.setSalePriceMax(null);
            return;
        }

        Long listMin = skus.stream()
                .map(ProductSkuEntity::getPrice)
                .filter(Objects::nonNull)
                .min(Long::compareTo)
                .orElse(null);
        Long listMax = skus.stream()
                .map(ProductSkuEntity::getPrice)
                .filter(Objects::nonNull)
                .max(Long::compareTo)
                .orElse(null);

        Long saleMin = skus.stream()
                .map(ProductSkuEntity::getSalePrice)
                .filter(Objects::nonNull)
                .min(Long::compareTo)
                .orElse(null);
        Long saleMax = skus.stream()
                .map(ProductSkuEntity::getSalePrice)
                .filter(Objects::nonNull)
                .max(Long::compareTo)
                .orElse(null);

        Long effectiveMin = skus.stream()
                .map(sku -> sku.getSalePrice() != null ? sku.getSalePrice() : sku.getPrice())
                .filter(Objects::nonNull)
                .min(Long::compareTo)
                .orElse(null);
        Long effectiveMax = skus.stream()
                .map(sku -> sku.getSalePrice() != null ? sku.getSalePrice() : sku.getPrice())
                .filter(Objects::nonNull)
                .max(Long::compareTo)
                .orElse(null);

        entity.setPriceMin(effectiveMin);
        entity.setPriceMax(effectiveMax);
        entity.setListPriceMin(listMin);
        entity.setListPriceMax(listMax);
        entity.setSalePriceMin(saleMin);
        entity.setSalePriceMax(saleMax);
    }

    private void validateDescriptionTextBlocks(ProductEntity.ProductDescription description) {
        if (description == null || description.getBlocks() == null) return;
        for (ProductEntity.DescriptionBlock block : description.getBlocks()) {
            if (block == null || !"text".equals(block.getType())) continue;
            InputValidator.requireNoHtmlTags(block.getContent(), "商品描述");
        }
    }

    private static final int MAX_TABLE_COLS = 10;
    private static final int MAX_TABLE_ROWS = 50;
    private static final int MAX_CELL_TEXT_LEN = 200;
    private static final int MAX_TABLE_JSON_BYTES = 20 * 1024;
    private static final int MAX_LIST_ITEMS = 50;
    private static final int MAX_LIST_JSON_BYTES = 20 * 1024;
    private static final com.fasterxml.jackson.databind.ObjectMapper DESC_MAPPER =
            new com.fasterxml.jackson.databind.ObjectMapper();

    private void validateDescriptionDtoTextBlocks(io.github.will413028.hawkr.product.dto.request.ProductDescriptionDTO description) {
        if (description == null || description.getBlocks() == null) return;
        for (io.github.will413028.hawkr.product.dto.request.DescriptionBlockDTO block : description.getBlocks()) {
            if (block == null || block.getType() == null) continue;
            switch (block.getType()) {
                case "text" -> validateTextBlock(block);
                case "table" -> validateTableBlock(block);
                case "list" -> validateListBlock(block);
                default -> {  }
            }
        }
    }

    private void validateTextBlock(io.github.will413028.hawkr.product.dto.request.DescriptionBlockDTO block) {
        if (block.getRuns() != null && !block.getRuns().isEmpty()) {
            for (io.github.will413028.hawkr.product.dto.request.InlineRunDTO run : block.getRuns()) {
                if (run == null) continue;
                requireRunTextNoHtml(run.getText());
                requireHrefHttpScheme(run.getHref());
            }
        } else {
            requireRunTextNoHtml(block.getContent());
        }
    }

    private void validateTableBlock(io.github.will413028.hawkr.product.dto.request.DescriptionBlockDTO block) {
        String tableJson = block.getTableJson();
        if (tableJson == null || tableJson.isBlank()) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "表格內容不可為空");
        }
        if (tableJson.getBytes(java.nio.charset.StandardCharsets.UTF_8).length > MAX_TABLE_JSON_BYTES) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "表格資料過大（上限 20KB）");
        }
        final com.fasterxml.jackson.databind.JsonNode root;
        try {
            root = DESC_MAPPER.readTree(tableJson);
        } catch (Exception e) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "表格資料格式錯誤");
        }
        com.fasterxml.jackson.databind.JsonNode rows = root.path("rows");
        if (!rows.isArray() || rows.isEmpty()) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "表格至少需 1 列 1 欄");
        }
        if (rows.size() > MAX_TABLE_ROWS) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "表格列數超出上限（最多 " + MAX_TABLE_ROWS + " 列）");
        }
        for (com.fasterxml.jackson.databind.JsonNode row : rows) {
            if (!row.isArray() || row.isEmpty()) {
                throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "表格至少需 1 列 1 欄");
            }
            if (row.size() > MAX_TABLE_COLS) {
                throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "表格欄數超出上限（最多 " + MAX_TABLE_COLS + " 欄）");
            }
            for (com.fasterxml.jackson.databind.JsonNode cell : row) {
                com.fasterxml.jackson.databind.JsonNode cellRuns = cell.path("runs");
                if (!cellRuns.isArray()) continue;
                StringBuilder cellText = new StringBuilder();
                for (com.fasterxml.jackson.databind.JsonNode run : cellRuns) {
                    String t = run.path("text").asText("");
                    cellText.append(t);
                    requireRunTextNoHtml(t);
                    requireHrefHttpScheme(run.path("href").asText(null));
                }
                if (cellText.length() > MAX_CELL_TEXT_LEN) {
                    throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "表格單一儲存格字數超出上限（最多 " + MAX_CELL_TEXT_LEN + " 字）");
                }
            }
        }
    }

    private void validateListBlock(io.github.will413028.hawkr.product.dto.request.DescriptionBlockDTO block) {
        String listJson = block.getListJson();
        if (listJson == null || listJson.isBlank()) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "清單內容不可為空");
        }
        if (listJson.getBytes(java.nio.charset.StandardCharsets.UTF_8).length > MAX_LIST_JSON_BYTES) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "清單資料過大（上限 20KB）");
        }
        final com.fasterxml.jackson.databind.JsonNode root;
        try {
            root = DESC_MAPPER.readTree(listJson);
        } catch (Exception e) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "清單資料格式錯誤");
        }
        com.fasterxml.jackson.databind.JsonNode items = root.path("items");
        if (!items.isArray() || items.isEmpty()) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "清單至少需 1 個項目");
        }
        if (items.size() > MAX_LIST_ITEMS) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "清單項目數超出上限（最多 " + MAX_LIST_ITEMS + " 項）");
        }
        for (com.fasterxml.jackson.databind.JsonNode item : items) {
            com.fasterxml.jackson.databind.JsonNode itemRuns = item.path("runs");
            if (!itemRuns.isArray()) continue;
            StringBuilder itemText = new StringBuilder();
            for (com.fasterxml.jackson.databind.JsonNode run : itemRuns) {
                String t = run.path("text").asText("");
                itemText.append(t);
                requireRunTextNoHtml(t);
                requireHrefHttpScheme(run.path("href").asText(null));
            }
            if (itemText.length() > MAX_CELL_TEXT_LEN) {
                throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "清單單一項目字數超出上限（最多 " + MAX_CELL_TEXT_LEN + " 字）");
            }
        }
    }

    private void requireRunTextNoHtml(String text) {
        try {
            InputValidator.requireNoHtmlTags(text, "商品描述");
        } catch (IllegalArgumentException e) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_DESCRIPTION_HTML_FORBIDDEN, e.getMessage());
        }
    }

    private void requireHrefHttpScheme(String href) {
        if (href == null || href.isBlank()) return;
        String lower = href.trim().toLowerCase();
        if (!lower.startsWith("http://") && !lower.startsWith("https://")) {
            throw new ProductBusinessException(
                    GrpcResponseCode.INVALID_DESCRIPTION_HREF,
                    "商品描述連結網址格式不支援（僅接受 http/https）");
        }
    }

    private void enrichSearchableFields(
            ProductEntity entity,
            List<HashtagService.UpsertedHashtag> hashtags,
            List<ProductSkuEntity> skus) {
        Set<Long> ids = new HashSet<>();
        if (entity.getCategoryLv1() != null) ids.add(entity.getCategoryLv1());
        if (entity.getCategoryLv2() != null) ids.add(entity.getCategoryLv2());
        if (entity.getCategory() != null) ids.add(entity.getCategory());
        Map<Long, String> nameMap = ids.isEmpty() ? Map.of() : categoryService.getCategoryNames(ids);
        entity.setCatL1Name(nameMap.get(entity.getCategoryLv1()));
        entity.setCatL2Name(nameMap.get(entity.getCategoryLv2()));
        entity.setCatL3Name(nameMap.get(entity.getCategory()));

        String pureDesc = io.github.will413028.hawkr.product.domain.text.DescriptionTextExtractor.extract(entity.getDescription());
        entity.setPureDescription(pureDesc);

        List<String> hashtagCanonicals = (hashtags == null) ? List.of() :
                hashtags.stream().map(HashtagService.UpsertedHashtag::canonical).toList();
        List<String> skuNames = (skus == null) ? List.of() :
                skus.stream()
                        .map(ProductSkuEntity::getSkuName)
                        .filter(Objects::nonNull)
                        .toList();
        String searchableText = io.github.will413028.hawkr.product.domain.text.SearchableTextBuilder.build(
                entity.getId(),
                entity.getName(),
                hashtagCanonicals,
                skuNames,
                entity.getCatL1Name(),
                entity.getCatL2Name(),
                entity.getCatL3Name(),
                pureDesc);
        entity.setSearchableText(searchableText);
    }

    private void processDescriptionImages(Long productId, ProductEntity.ProductDescription description) {
        if (description == null || description.getBlocks() == null || description.getBlocks().isEmpty()) {
            return;
        }

        List<ProductEntity.DescriptionBlock> imageBlocks = description.getBlocks().stream()
                .filter(block -> "image".equals(block.getType()))
                .filter(block -> block.getStagedToken() != null && !block.getStagedToken().isEmpty())
                .collect(Collectors.toList());

        if (imageBlocks.isEmpty()) {
            return;
        }

        List<String> stagedTokens = imageBlocks.stream()
                .map(ProductEntity.DescriptionBlock::getStagedToken)
                .collect(Collectors.toList());

        List<MediaGrpcClient.FinalizedImage> finalized =
                mediaGrpcClient.finalizeImages(stagedTokens, AssetReferenceType.PRODUCT_DESC.value());

        Map<String, MediaGrpcClient.FinalizedImage> tokenToFinalized = finalized.stream()
                .collect(Collectors.toMap(MediaGrpcClient.FinalizedImage::getStagedToken, f -> f, (a, b) -> a));

        for (ProductEntity.DescriptionBlock block : imageBlocks) {
            MediaGrpcClient.FinalizedImage img = tokenToFinalized.get(block.getStagedToken());
            if (img != null) {
                block.setAssetId(img.getAssetId());
                block.setObjectKey(img.getObjectKey());
                block.setStagedToken(null);
            }
        }

        log.info("descriptionImagesProcessed", "描述圖片處理完成，product_id=" + productId + "，image_count=" + imageBlocks.size());
    }

    private void processDescriptionImageUpdate(
            Long productId,
            ProductEntity.ProductDescription oldDescription,
            ProductEntity.ProductDescription newDescription
    ) {
        if (newDescription == null) {
            return;
        }

        List<ProductEntity.DescriptionBlock> newImageBlocks = new ArrayList<>();
        if (newDescription.getBlocks() != null) {
            for (ProductEntity.DescriptionBlock block : newDescription.getBlocks()) {
                if ("image".equals(block.getType())
                        && block.getStagedToken() != null && !block.getStagedToken().isEmpty()) {
                    newImageBlocks.add(block);
                }
            }
        }

        if (!newImageBlocks.isEmpty()) {
            List<String> stagedTokens = newImageBlocks.stream()
                    .map(ProductEntity.DescriptionBlock::getStagedToken)
                    .collect(Collectors.toList());

            List<MediaGrpcClient.FinalizedImage> finalized =
                    mediaGrpcClient.finalizeImages(stagedTokens, AssetReferenceType.PRODUCT_DESC.value());

            Map<String, MediaGrpcClient.FinalizedImage> tokenToFinalized = finalized.stream()
                    .collect(Collectors.toMap(MediaGrpcClient.FinalizedImage::getStagedToken, f -> f, (a, b) -> a));

            for (ProductEntity.DescriptionBlock block : newImageBlocks) {
                MediaGrpcClient.FinalizedImage img = tokenToFinalized.get(block.getStagedToken());
                if (img != null) {
                    block.setAssetId(img.getAssetId());
                    block.setObjectKey(img.getObjectKey());
                    block.setStagedToken(null);
                }
            }

            log.info("descriptionImagesFinalized", "描述圖片已確認，product_id=" + productId + "，finalized_count=" + newImageBlocks.size());
        }
    }

    private void linkGalleryImages(Long productId, List<ProductEntity.GalleryItem> gallery, String refType) {
        List<String> assetIds = collectGalleryAssetIds(gallery);
        if (assetIds.isEmpty()) {
            return;
        }
        mediaGrpcClient.linkImages(assetIds, refType, productId.toString());
    }

    private void linkDescriptionImages(Long productId, ProductEntity.ProductDescription description, String refType) {
        List<String> assetIds = collectDescriptionAssetIds(description);
        if (assetIds.isEmpty()) {
            return;
        }
        mediaGrpcClient.linkImages(assetIds, refType, productId.toString());
    }

    private void linkAndUnlinkGalleryImages(
            Long productId,
            List<ProductEntity.GalleryItem> oldGallery,
            List<ProductEntity.GalleryItem> newGallery
    ) {
        Set<String> oldAssetIds = new HashSet<>(collectGalleryAssetIds(oldGallery));
        Set<String> newAssetIds = new HashSet<>(collectGalleryAssetIds(newGallery));

        List<String> toLink = newAssetIds.stream()
                .filter(id -> !oldAssetIds.contains(id))
                .collect(Collectors.toList());
        if (!toLink.isEmpty()) {
            mediaGrpcClient.linkImages(toLink, AssetReferenceType.PRODUCT.value(), productId.toString());
        }

        List<String> toUnlink = oldAssetIds.stream()
                .filter(id -> !newAssetIds.contains(id))
                .collect(Collectors.toList());
        if (!toUnlink.isEmpty()) {
            try {
                mediaGrpcClient.unlinkImages(toUnlink, AssetReferenceType.PRODUCT.value(), productId.toString());
            } catch (Exception e) {
                log.error("galleryUnlinkFailed", "商品圖庫引用解除失敗，product_id=" + productId + "，error=" + e.getMessage(), e);
            }
        }
    }

    private void linkAndUnlinkDescriptionImages(
            Long productId,
            ProductEntity.ProductDescription oldDescription,
            ProductEntity.ProductDescription newDescription
    ) {
        Set<String> oldAssetIds = new HashSet<>(collectDescriptionAssetIds(oldDescription));
        Set<String> newAssetIds = new HashSet<>(collectDescriptionAssetIds(newDescription));

        List<String> toLink = newAssetIds.stream()
                .filter(id -> !oldAssetIds.contains(id))
                .collect(Collectors.toList());
        if (!toLink.isEmpty()) {
            mediaGrpcClient.linkImages(toLink, AssetReferenceType.PRODUCT_DESC.value(), productId.toString());
        }

        List<String> toUnlink = oldAssetIds.stream()
                .filter(id -> !newAssetIds.contains(id))
                .collect(Collectors.toList());
        if (!toUnlink.isEmpty()) {
            try {
                mediaGrpcClient.unlinkImages(toUnlink, AssetReferenceType.PRODUCT_DESC.value(), productId.toString());
            } catch (Exception e) {
                log.error("descriptionUnlinkFailed", "描述圖片引用解除失敗，product_id=" + productId + "，error=" + e.getMessage(), e);
            }
        }
    }

    private void releaseProductMediaReferences(Long productId) {
        List<String> refIds = List.of(productId.toString());
        try {
            mediaGrpcClient.releaseReferences(AssetReferenceType.PRODUCT.value(), refIds);
        } catch (Exception e) {
            log.error("productMediaReleaseFailed", "商品展示圖引用釋放失敗（商品已刪除），product_id=" + productId + "，error=" + e.getMessage(), e);
        }
        try {
            mediaGrpcClient.releaseReferences(AssetReferenceType.PRODUCT_DESC.value(), refIds);
        } catch (Exception e) {
            log.error("descriptionMediaReleaseFailed", "商品描述圖引用釋放失敗（商品已刪除），product_id=" + productId + "，error=" + e.getMessage(), e);
        }
    }

    private List<String> collectGalleryAssetIds(List<ProductEntity.GalleryItem> gallery) {
        return mediaReferenceLinker.collectGalleryAssetIds(gallery);
    }

    private List<String> collectDescriptionAssetIds(ProductEntity.ProductDescription description) {
        return mediaReferenceLinker.collectDescriptionAssetIds(description);
    }

    public Optional<ProductSkuEntity> findSkuById(Long skuId) {
        return productSkuRepository.findById(skuId);
    }

    public List<ProductSkuEntity> findSkusByIds(List<Long> skuIds) {
        if (skuIds == null || skuIds.isEmpty()) {
            return List.of();
        }
        return productSkuRepository.selectBatchIds(skuIds);
    }

    public List<io.github.will413028.hawkr.product.entity.projection.SkuCartProjection> findSkuCartInfoByIds(List<Long> skuIds) {
        if (skuIds == null || skuIds.isEmpty()) {
            return List.of();
        }
        return productSkuRepository.findCartInfoBySkuIds(skuIds);
    }

    public Optional<ProductEntity> findProductById(Long productId) {
        return productRepository.findById(productId);
    }

    public List<ProductEntity> findProductsByIds(List<Long> productIds) {
        if (productIds == null || productIds.isEmpty()) {
            return List.of();
        }
        return productRepository.selectBatchIds(productIds);
    }

    public List<ProductListItemDTO> getProductsByIds(List<Long> productIds, boolean includeInactive) {
        if (productIds == null || productIds.isEmpty()) {
            return List.of();
        }

        List<ProductEntity> entities = productRepository.selectBatchIds(productIds);

        Set<Long> exposableStores = Set.of();
        if (!includeInactive) {
            Set<Long> storeIds = entities.stream().map(ProductEntity::getStoreId)
                    .filter(Objects::nonNull).collect(Collectors.toSet());
            if (!storeIds.isEmpty()) {
                exposableStores = new HashSet<>(storeExposureRepository.findExposableStoreIds(storeIds));
            }
        }
        final Set<Long> visibleStores = exposableStores;

        return entities.stream()
                .filter(e -> e.getDeletedAt() == null)
                .filter(e -> includeInactive
                        || (ProductStatus.ACTIVE.value().equals(e.getStatus()) && visibleStores.contains(e.getStoreId())))
                .map(productEntityConverter::toListItemDTO)
                .collect(Collectors.toList());
    }

    @Transactional
    public void softDeleteProduct(String productId, long storeId) {
        Long id = Long.parseLong(productId);

        ProductEntity entity = productRepository.findById(id)
                .orElseThrow(() -> new ProductNotFoundException(productId));

        if (entity.getDeletedAt() != null) {
            throw new ProductNotFoundException(productId);
        }

        if (!entity.getStoreId().equals(storeId)) {
            throw new ProductAccessDeniedException(productId, "非商品擁有者");
        }

        boolean wasActive = ProductStatus.ACTIVE.value().equals(entity.getStatus());

        certificationApplicationService.withdrawSubmittedOnProductDeleted(id);

        productRepository.deleteById(id);

        releaseProductMediaReferences(id);

        cacheService.evictProductDetail(productId);
        cacheService.evictProductListForWrite(storeId);

        if (wasActive) {
            revalidateProductAndSeller(id, storeId);
        } else {
            revalidateProduct(id);
        }

        log.info("ProductService.softDeleteProduct.success",
                "商品軟刪除成功，product_id=" + productId,
                "store_id", String.valueOf(storeId));
    }

    public List<io.github.will413028.hawkr.product.repository.ProductRepository.OriginSummaryRow>
            getPublicOriginsSummary(Long categoryId, int limit) {
        int effectiveLimit = limit;
        if (effectiveLimit <= 0) effectiveLimit = 50;
        if (effectiveLimit > 100) effectiveLimit = 100;

        int categoryLevel = 0;
        Long categoryFilter = categoryId;
        if (categoryFilter != null && categoryFilter > 0) {
            categoryLevel = categoryService.detectCategoryLevel(categoryFilter);
            if (categoryLevel == -1) {
                throw new IllegalArgumentException("分類 ID " + categoryFilter + " 不存在");
            }
        } else {
            categoryFilter = null;
        }

        String cacheKey = cacheService.generateOriginsSummaryCacheKey(categoryFilter, effectiveLimit);
        Optional<List<io.github.will413028.hawkr.product.repository.ProductRepository.OriginSummaryRow>> cached =
                cacheService.getOriginsSummary(cacheKey);
        if (cached.isPresent()) {
            log.info("originsSummary.cacheHit", "產地聚合快取命中", "cache_key", cacheKey);
            return cached.get();
        }

        List<io.github.will413028.hawkr.product.repository.ProductRepository.OriginSummaryRow> rows =
                productRepository.findPublicOriginsSummary(categoryFilter, categoryLevel, effectiveLimit);

        cacheService.cacheOriginsSummary(cacheKey, rows);
        log.info("originsSummary.success", "查詢產地聚合，count=" + rows.size());
        return rows;
    }

    public List<io.github.will413028.hawkr.product.domain.ProductSellerCitySummaryPolicy.Summary>
            getPublicSellerCitiesSummary() {
        var cities = sellerGrpcClient.listPublicStoresByCity();
        Map<Long, Long> productCounts = productRepository.findPublicProductCountsByStore().stream()
                .filter(row -> row.getStoreId() != null)
                .collect(Collectors.toMap(
                        io.github.will413028.hawkr.product.repository.ProductRepository.StoreProductCountRow::getStoreId,
                        row -> row.getProductCount() != null ? row.getProductCount() : 0L));
        return io.github.will413028.hawkr.product.domain.ProductSellerCitySummaryPolicy.aggregate(cities, productCounts);
    }

    public List<Long> listStoreIDsWithPublicProducts() {
        return productRepository.findPublicProductCountsByStore().stream()
                .map(io.github.will413028.hawkr.product.repository.ProductRepository.StoreProductCountRow::getStoreId)
                .filter(Objects::nonNull)
                .toList();
    }

    private SellerInfoDTO buildSellerInfo(Long storeId) {
        if (storeId == null) {
            return sellerInfoAssembler.from(null, null);
        }
        SellerMeta meta = sellerGrpcClient.getSellerMeta(storeId);
        return sellerInfoAssembler.from(storeId, meta);
    }

    public boolean hasProductsInCategory(Long categoryId, int level) {
        if (categoryId == null || level < 1 || level > 3) {
            return false;
        }
        return productRepository.existsInCategoryLevel(categoryId, level);
    }

    public ProductListResultDTO listProductsByCategory(Long categoryId, int page, int pageSize) {
        if (categoryId == null) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "category_id 不可為空");
        }
        int level = categoryService.detectCategoryLevel(categoryId);
        if (level < 1) {
            throw new ProductBusinessException(GrpcResponseCode.CATEGORY_NOT_FOUND);
        }

        ProductQueryDTO query = new ProductQueryDTO();
        query.setCategoryIds(java.util.List.of(categoryId));
        query.setPage(page);
        query.setPageSize(pageSize);
        return getProductList(query);
    }

    @Transactional
    public int batchChangeProductCategory(
            List<Long> productIds,
            Long sourceCategoryId,
            Long targetCategoryId,
            Long updatedBy) {
        if (targetCategoryId == null) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "target_category_id 不可為空");
        }
        boolean hasIds = productIds != null && !productIds.isEmpty();
        boolean hasSource = sourceCategoryId != null;
        if (hasIds == hasSource) {
            throw new ProductBusinessException(
                    GrpcResponseCode.INVALID_PARAM,
                    "product_ids 與 source_category_id 擇一傳入");
        }

        int targetLevel = categoryService.detectCategoryLevel(targetCategoryId);
        if (targetLevel == -1) {
            throw new ProductBusinessException(GrpcResponseCode.CATEGORY_NOT_FOUND, "target_category_id 不存在");
        }
        if (targetLevel != 3) {
            throw new ProductBusinessException(GrpcResponseCode.CATEGORY_LEVEL_INVALID, "target_category_id 必須為第三層");
        }
        if (!categoryService.isActive(targetCategoryId)) {
            throw new ProductBusinessException(GrpcResponseCode.CATEGORY_NOT_FOUND, "target_category_id 已被軟刪除");
        }

        Long lv2Id = categoryService.getParentId(targetCategoryId);
        Long lv1Id = lv2Id != null ? categoryService.getLv1Id(lv2Id) : null;
        if (lv2Id == null || lv1Id == null) {
            throw new ProductBusinessException(GrpcResponseCode.CATEGORY_NOT_FOUND, "目標分類層級不完整");
        }

        List<Long> ids;
        if (hasIds) {
            ids = productIds;
        } else {
            int sourceLevel = categoryService.detectCategoryLevel(sourceCategoryId);
            if (sourceLevel == -1) {
                throw new ProductBusinessException(GrpcResponseCode.CATEGORY_NOT_FOUND, "source_category_id 不存在");
            }
            if (sourceLevel != 3) {
                throw new ProductBusinessException(GrpcResponseCode.CATEGORY_LEVEL_INVALID, "source_category_id 必須為第三層");
            }
            ids = productRepository.findIdsByCategoryLevel(sourceCategoryId, 3);
        }
        if (ids.isEmpty()) {
            return 0;
        }

        int affected = productRepository.batchUpdateCategoryHierarchy(
                ids, targetCategoryId, lv2Id, lv1Id, updatedBy);

        productCascadeService.reflow(ids, "BATCH_CHANGE_CATEGORY");

        cacheService.evictAllProductLists();
        for (Long id : ids) {
            cacheService.evictProductDetail(String.valueOf(id));
        }

        productRevalidationService.revalidateProducts(ids);

        log.info("batchChangeProductCategory.success",
                "affected=" + affected + "，target=" + targetCategoryId + "（lv2=" + lv2Id + "，lv1=" + lv1Id + "）");
        return affected;
    }
}
