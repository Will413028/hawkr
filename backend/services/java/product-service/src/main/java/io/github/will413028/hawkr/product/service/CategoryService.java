package io.github.will413028.hawkr.product.service;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.common.utils.code.CommonStatus;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.product.dto.response.CategoryHierarchyDTO;
import io.github.will413028.hawkr.product.entity.CategoryEntity;
import io.github.will413028.hawkr.product.exception.ProductBusinessException;
import io.github.will413028.hawkr.product.repository.CategoryRepository;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.time.LocalDateTime;
import java.util.*;
import java.util.stream.Collectors;

@Service
public class CategoryService {
    private static final ObsLogger log = ObsLogger.forClass(CategoryService.class);

    private final CategoryRepository categoryRepository;
    private final CategoryCacheService cacheService;
    private final ProductCascadeService productCascadeService;

    private final ProductRevalidationService productRevalidationService;

    public CategoryService(CategoryRepository categoryRepository,
                           CategoryCacheService cacheService,
                           ProductCascadeService productCascadeService,
                           ProductRevalidationService productRevalidationService) {
        this.categoryRepository = categoryRepository;
        this.cacheService = cacheService;
        this.productCascadeService = productCascadeService;
        this.productRevalidationService = productRevalidationService;
    }

    public List<CategoryEntity> getCategoryTree(boolean activeOnly) {
        List<CategoryEntity> all = activeOnly
                ? cacheService.findByStatus(CommonStatus.ACTIVE.value())
                : cacheService.findAll();

        if (all.isEmpty()) {
            return new ArrayList<>();
        }

        Map<Long, CategoryEntity> idMap = all.stream()
                .collect(Collectors.toMap(CategoryEntity::getId, c -> c));

        for (CategoryEntity c : all) {
            if (c.getParentId() != null) {
                CategoryEntity parent = idMap.get(c.getParentId());
                if (parent != null) {
                    c.setParentName(parent.getName());
                }
            }
            c.setChildren(new ArrayList<>());
        }

        List<CategoryEntity> roots = new ArrayList<>();
        for (CategoryEntity c : all) {
            if (c.getParentId() == null) {
                roots.add(c);
            } else {
                CategoryEntity parent = idMap.get(c.getParentId());
                if (parent != null) {
                    parent.getChildren().add(c);
                }
            }
        }
        sortCategoryTree(roots);
        return roots;
    }

    public List<CategoryEntity> getChildCategories(Long parentId) {
        if (parentId == null || parentId < 0) {
            return new ArrayList<>();
        }
        if (parentId == 0) {
            return cacheService.findTopCategories().stream()
                    .filter(c -> CommonStatus.ACTIVE.value().equals(c.getStatus()))
                    .collect(Collectors.toList());
        }

        Optional<CategoryEntity> parentOpt = cacheService.findById(parentId);
        if (parentOpt.isEmpty()) {
            return new ArrayList<>();
        }
        CategoryEntity parent = parentOpt.get();

        List<CategoryEntity> children = cacheService.findByParentId(parentId).stream()
                .filter(c -> CommonStatus.ACTIVE.value().equals(c.getStatus()))
                .collect(Collectors.toList());
        for (CategoryEntity child : children) {
            child.setParentName(parent.getName());
        }
        return children;
    }

    @Transactional
    public CategoryEntity createCategory(Long parentId, String name, Long createdBy) {
        if (name == null || name.trim().isEmpty()) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "name 不可為空");
        }
        String trimmedName = name.trim();

        Long resolvedParentId = (parentId != null && parentId > 0) ? parentId : null;
        if (resolvedParentId != null) {
            CategoryEntity parent = cacheService.findById(resolvedParentId)
                    .orElseThrow(() -> new ProductBusinessException(
                            GrpcResponseCode.CATEGORY_NOT_FOUND,
                            "父分類不存在，parent_id=" + resolvedParentId));
            if (CommonStatus.INACTIVE.value().equals(parent.getStatus())) {
                throw new ProductBusinessException(
                        GrpcResponseCode.CATEGORY_PARENT_DELETED,
                        "父分類已被軟刪除，parent_id=" + resolvedParentId);
            }
        }

        Optional<CategoryEntity> existing = categoryRepository.findByNameAndParentId(trimmedName, resolvedParentId);
        if (existing.isPresent()) {
            CategoryEntity e = existing.get();
            if (CommonStatus.ACTIVE.value().equals(e.getStatus())) {
                log.info("createCategory.autoApply",
                        "自動套用既有 ACTIVE 分類，id=" + e.getId() + "，name=" + trimmedName);
                fillParentName(e);
                return e;
            }
            if (CommonStatus.INACTIVE.value().equals(e.getStatus())) {
                throw new ProductBusinessException(GrpcResponseCode.CATEGORY_NAME_RESERVED);
            }
        }

        CategoryEntity newCat = new CategoryEntity();
        newCat.setName(trimmedName);
        newCat.setParentId(resolvedParentId);
        newCat.setStatus(CommonStatus.ACTIVE.value());
        newCat.setCreatedBy(createdBy != null ? String.valueOf(createdBy) : "system");
        newCat.setUpdatedBy(createdBy != null ? String.valueOf(createdBy) : null);

        categoryRepository.insert(newCat);
        cacheService.evict();
        fillParentName(newCat);

        productRevalidationService.revalidateCategory(newCat.getId());

        log.info("createCategory.success",
                "新增分類成功，id=" + newCat.getId() + "，name=" + trimmedName + "，parent_id=" + resolvedParentId);
        return newCat;
    }

    @Transactional
    public CategoryEntity updateCategoryName(Long categoryId, String newName, Long updatedBy) {
        if (categoryId == null) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "category_id 不可為空");
        }
        if (newName == null || newName.trim().isEmpty()) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "name 不可為空");
        }
        String trimmedName = newName.trim();

        CategoryEntity entity = categoryRepository.findById(categoryId)
                .orElseThrow(() -> new ProductBusinessException(GrpcResponseCode.CATEGORY_NOT_FOUND));
        if (CommonStatus.INACTIVE.value().equals(entity.getStatus())) {
            throw new ProductBusinessException(GrpcResponseCode.CATEGORY_NOT_FOUND, "分類已被軟刪除");
        }

        if (trimmedName.equals(entity.getName())) {
            return entity;
        }

        Optional<CategoryEntity> conflict = categoryRepository.findByNameAndParentId(trimmedName, entity.getParentId());
        if (conflict.isPresent() && !conflict.get().getId().equals(entity.getId())) {
            CategoryEntity c = conflict.get();
            if (CommonStatus.ACTIVE.value().equals(c.getStatus())) {
                throw new ProductBusinessException(GrpcResponseCode.CATEGORY_NAME_TAKEN);
            }
            if (CommonStatus.INACTIVE.value().equals(c.getStatus())) {
                throw new ProductBusinessException(GrpcResponseCode.CATEGORY_NAME_RESERVED);
            }
        }

        entity.setName(trimmedName);
        entity.setUpdatedBy(updatedBy != null ? String.valueOf(updatedBy) : null);
        categoryRepository.updateById(entity);
        cacheService.evict();

        List<Long> affectedProductIds = cascadeReflowAfterCategoryRename(categoryId);

        productRevalidationService.revalidateCategoryWithProducts(categoryId, affectedProductIds);

        fillParentName(entity);
        log.info("updateCategoryName.success",
                "改名成功，id=" + categoryId + "，new_name=" + trimmedName);
        return entity;
    }

    private List<Long> cascadeReflowAfterCategoryRename(Long categoryId) {
        int level = detectCategoryLevel(categoryId);
        if (level == -1) return List.of();
        List<Long> affectedIds = productCascadeService.findProductIdsByCategoryLevel(categoryId, level);
        if (affectedIds.isEmpty()) return List.of();
        productCascadeService.reflow(affectedIds, "CATEGORY_RENAME_CASCADE");
        return affectedIds;
    }

    @Transactional
    public List<Long> softDelete(
            List<Long> categoryIds,
            Long updatedBy,
            ProductExistsChecker productExistsChecker) {
        if (categoryIds == null || categoryIds.isEmpty()) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "category_ids 不可為空");
        }

        List<CategoryEntity> targets = new ArrayList<>();
        for (Long id : categoryIds) {
            CategoryEntity e = categoryRepository.findById(id)
                    .orElseThrow(() -> new ProductBusinessException(
                            GrpcResponseCode.CATEGORY_NOT_FOUND,
                            "分類不存在，id=" + id));
            if (!CommonStatus.ACTIVE.value().equals(e.getStatus())) {
                throw new ProductBusinessException(
                        GrpcResponseCode.CATEGORY_NOT_FOUND,
                        "分類非 ACTIVE，無法刪除，id=" + id);
            }
            targets.add(e);
        }

        targets.sort((a, b) -> Integer.compare(detectCategoryLevel(b.getId()), detectCategoryLevel(a.getId())));

        Set<Long> beingDeleted = new HashSet<>(categoryIds);
        LocalDateTime now = DateTimeUtils.nowUtc();
        List<Long> deletedIds = new ArrayList<>();

        for (CategoryEntity entity : targets) {
            if (categoryRepository.hasActiveChildren(entity.getId())) {
                List<CategoryEntity> activeChildren = cacheService.findByParentId(entity.getId()).stream()
                        .filter(c -> CommonStatus.ACTIVE.value().equals(c.getStatus()))
                        .filter(c -> !beingDeleted.contains(c.getId()))
                        .toList();
                if (!activeChildren.isEmpty()) {
                    throw new ProductBusinessException(
                            GrpcResponseCode.CATEGORY_HAS_CHILDREN,
                            "分類底下尚有 ACTIVE 子分類，id=" + entity.getId());
                }
            }

            if (productExistsChecker.hasProducts(entity.getId(), detectCategoryLevel(entity.getId()))) {
                throw new ProductBusinessException(
                        GrpcResponseCode.CATEGORY_HAS_PRODUCTS,
                        "分類底下尚有商品，id=" + entity.getId());
            }

            int affected = categoryRepository.softDelete(
                    entity.getId(), now, updatedBy != null ? String.valueOf(updatedBy) : null);
            if (affected != 1) {
                throw new ProductBusinessException(
                        GrpcResponseCode.INTERNAL_ERROR,
                        "軟刪除影響筆數異常，id=" + entity.getId() + "，affected=" + affected);
            }
            deletedIds.add(entity.getId());
        }

        cacheService.evict();

        productRevalidationService.revalidateCategories(deletedIds);

        log.info("softDelete.success", "批次軟刪除成功，count=" + deletedIds.size());
        return deletedIds;
    }

    @FunctionalInterface
    public interface ProductExistsChecker {
        boolean hasProducts(Long categoryId, int level);
    }

    @Transactional
    public CategoryEntity restore(Long categoryId, Long updatedBy) {
        if (categoryId == null) {
            throw new ProductBusinessException(GrpcResponseCode.INVALID_PARAM, "category_id 不可為空");
        }

        CategoryEntity entity = categoryRepository.findById(categoryId)
                .orElseThrow(() -> new ProductBusinessException(GrpcResponseCode.CATEGORY_NOT_FOUND));
        if (!CommonStatus.INACTIVE.value().equals(entity.getStatus())) {
            throw new ProductBusinessException(GrpcResponseCode.CATEGORY_NOT_DELETED);
        }

        if (entity.getParentId() != null) {
            CategoryEntity parent = categoryRepository.findById(entity.getParentId())
                    .orElseThrow(() -> new ProductBusinessException(
                            GrpcResponseCode.CATEGORY_PARENT_DELETED, "父分類不存在"));
            if (CommonStatus.INACTIVE.value().equals(parent.getStatus())) {
                throw new ProductBusinessException(GrpcResponseCode.CATEGORY_PARENT_DELETED);
            }
        }

        Optional<CategoryEntity> sameName = categoryRepository.findByNameAndParentId(entity.getName(), entity.getParentId());
        if (sameName.isPresent() && !sameName.get().getId().equals(entity.getId())
                && CommonStatus.ACTIVE.value().equals(sameName.get().getStatus())) {
            throw new ProductBusinessException(GrpcResponseCode.CATEGORY_NAME_TAKEN);
        }

        LocalDateTime now = DateTimeUtils.nowUtc();
        int affected = categoryRepository.restore(
                entity.getId(), now, updatedBy != null ? String.valueOf(updatedBy) : null);
        if (affected != 1) {
            throw new ProductBusinessException(
                    GrpcResponseCode.INTERNAL_ERROR,
                    "還原影響筆數異常，id=" + entity.getId() + "，affected=" + affected);
        }
        cacheService.evict();

        productRevalidationService.revalidateCategory(entity.getId());

        CategoryEntity refreshed = categoryRepository.findById(entity.getId()).orElse(entity);
        fillParentName(refreshed);
        log.info("restore.success", "還原成功，id=" + categoryId);
        return refreshed;
    }

    public String getCategoryName(Long categoryId) {
        if (categoryId == null) {
            return null;
        }
        return cacheService.findById(categoryId)
                .map(CategoryEntity::getName)
                .orElse(null);
    }

    public String getActiveCategoryName(Long categoryId) {
        if (categoryId == null) {
            return null;
        }
        return cacheService.findById(categoryId)
                .filter(c -> CommonStatus.ACTIVE.value().equals(c.getStatus()))
                .map(CategoryEntity::getName)
                .orElse(null);
    }

    public Map<Long, String> getCategoryNames(Set<Long> categoryIds) {
        if (categoryIds == null || categoryIds.isEmpty()) {
            return new HashMap<>();
        }
        Map<Long, CategoryEntity> map = cacheService.getAllCategoryMap();
        return categoryIds.stream()
                .filter(map::containsKey)
                .collect(Collectors.toMap(id -> id, id -> map.get(id).getName()));
    }

    public CategoryHierarchyDTO getCategoryHierarchy(Long lv3Id, Long lv2Id) {
        if (lv3Id == null) {
            return null;
        }
        CategoryEntity lv3 = cacheService.findById(lv3Id).orElse(null);
        if (lv3 == null) {
            return null;
        }

        CategoryHierarchyDTO dto = CategoryHierarchyDTO.builder()
                .lv3Id(lv3.getId()).lv3Name(lv3.getName()).build();

        if (lv2Id != null) {
            CategoryEntity lv2 = cacheService.findById(lv2Id).orElse(null);
            if (lv2 != null) {
                dto.setLv2Id(lv2.getId());
                dto.setLv2Name(lv2.getName());
                if (lv2.getParentId() != null) {
                    CategoryEntity lv1 = cacheService.findById(lv2.getParentId()).orElse(null);
                    if (lv1 != null) {
                        dto.setLv1Id(lv1.getId());
                        dto.setLv1Name(lv1.getName());
                    }
                }
            }
        }
        return dto;
    }

    public boolean isActive(Long categoryId) {
        if (categoryId == null) {
            return false;
        }
        return cacheService.findById(categoryId)
                .map(c -> CommonStatus.ACTIVE.value().equals(c.getStatus()))
                .orElse(false);
    }

    public Long getParentId(Long categoryId) {
        if (categoryId == null) {
            return null;
        }
        return cacheService.findById(categoryId)
                .map(CategoryEntity::getParentId)
                .orElse(null);
    }

    public Long getLv1Id(Long categoryLv2Id) {
        if (categoryLv2Id == null) {
            return null;
        }
        return cacheService.findById(categoryLv2Id)
                .map(CategoryEntity::getParentId)
                .orElse(null);
    }

    public int detectCategoryLevel(Long categoryId) {
        if (categoryId == null) {
            return -1;
        }
        CategoryEntity cat = cacheService.findById(categoryId).orElse(null);
        if (cat == null) {
            return -1;
        }
        if (cat.getParentId() == null) {
            return 1;
        }
        CategoryEntity parent = cacheService.findById(cat.getParentId()).orElse(null);
        if (parent == null) {
            return -1;
        }
        if (parent.getParentId() == null) {
            return 2;
        }
        return 3;
    }

    private void fillParentName(CategoryEntity entity) {
        if (entity.getParentId() != null) {
            cacheService.findById(entity.getParentId())
                    .ifPresent(p -> entity.setParentName(p.getName()));
        }
    }

    private void sortCategoryTree(List<CategoryEntity> categories) {
        if (categories == null || categories.isEmpty()) {
            return;
        }
        categories.sort(Comparator.comparing(CategoryEntity::getId));
        for (CategoryEntity c : categories) {
            if (c.getChildren() != null && !c.getChildren().isEmpty()) {
                sortCategoryTree(c.getChildren());
            }
        }
    }
}
