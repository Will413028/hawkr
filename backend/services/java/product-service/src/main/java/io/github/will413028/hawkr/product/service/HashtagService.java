package io.github.will413028.hawkr.product.service;

import io.github.will413028.hawkr.common.utils.TsidUtil;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.product.domain.hashtag.HashtagInputValidator;
import io.github.will413028.hawkr.product.domain.hashtag.NormalizedHashtag;
import io.github.will413028.hawkr.product.entity.HashtagEntity;
import io.github.will413028.hawkr.product.entity.ProductHashtagEntity;
import io.github.will413028.hawkr.product.repository.HashtagRepository;
import io.github.will413028.hawkr.product.repository.ProductHashtagRepository;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;

import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.stream.Collectors;

@Service
public class HashtagService {
    private static final ObsLogger log = ObsLogger.forClass(HashtagService.class);

    public static final int DEFAULT_SUGGEST_LIMIT = 10;
    public static final int MAX_SUGGEST_LIMIT = 50;

    private final HashtagRepository hashtagRepository;
    private final ProductHashtagRepository productHashtagRepository;

    public HashtagService(HashtagRepository hashtagRepository, ProductHashtagRepository productHashtagRepository) {
        this.hashtagRepository = hashtagRepository;
        this.productHashtagRepository = productHashtagRepository;
    }

    public enum SearchMode { PREFIX, CONTAIN }

    public record HashtagApplyResult(
            List<UpsertedHashtag> finalBindings,
            List<Long> addedHashtagIds,
            List<Long> removedHashtagIds
    ) {}

    public record UpsertedHashtag(Long id, String canonical, String display) {}

    @Transactional(propagation = Propagation.MANDATORY)
    public List<UpsertedHashtag> upsertHashtags(List<String> rawHashtags) {
        List<NormalizedHashtag> normalized = HashtagInputValidator.requireHashtagSet(rawHashtags);
        if (normalized.isEmpty()) {
            return List.of();
        }
        List<UpsertedHashtag> out = new ArrayList<>(normalized.size());
        for (NormalizedHashtag n : normalized) {
            Long id = hashtagRepository.upsertByName(TsidUtil.generate(), n.canonical());
            out.add(new UpsertedHashtag(id, n.canonical(), n.display()));
        }
        return out;
    }

    @Transactional(propagation = Propagation.MANDATORY)
    public HashtagApplyResult applyProductHashtags(
            Long productId,
            List<UpsertedHashtag> targets) {
        List<ProductHashtagEntity> currentRows = productHashtagRepository.findByProductId(productId);
        Map<Long, ProductHashtagEntity> currentMap = currentRows.stream()
                .collect(Collectors.toMap(ProductHashtagEntity::getHashtagId, r -> r));

        Map<Long, UpsertedHashtag> targetMap = new LinkedHashMap<>();
        for (int i = 0; i < targets.size(); i++) {
            targetMap.putIfAbsent(targets.get(i).id(), targets.get(i));
        }

        Set<Long> currentIds = currentMap.keySet();
        Set<Long> targetIds = targetMap.keySet();

        Set<Long> addedSet = new HashSet<>(targetIds);
        addedSet.removeAll(currentIds);
        Set<Long> removedSet = new HashSet<>(currentIds);
        removedSet.removeAll(targetIds);

        if (!removedSet.isEmpty()) {
            List<Long> removedSorted = removedSet.stream().sorted().toList();
            productHashtagRepository.deleteByProductAndHashtags(productId, removedSorted);
        }

        short pos = 0;
        List<ProductHashtagEntity> toInsert = new ArrayList<>();
        for (Map.Entry<Long, UpsertedHashtag> e : targetMap.entrySet()) {
            Long hid = e.getKey();
            UpsertedHashtag u = e.getValue();
            ProductHashtagEntity existing = currentMap.get(hid);
            if (existing == null) {
                ProductHashtagEntity row = new ProductHashtagEntity();
                row.setProductId(productId);
                row.setHashtagId(hid);
                row.setDisplayName(u.display());
                row.setPosition(pos);
                toInsert.add(row);
            } else if (!u.display().equals(existing.getDisplayName()) || existing.getPosition() == null
                    || existing.getPosition() != pos) {
                productHashtagRepository.updateBinding(productId, hid, u.display(), pos);
            }
            pos++;
        }
        if (!toInsert.isEmpty()) {
            productHashtagRepository.batchInsert(toInsert);
        }

        List<Long> addedSortedFinal = addedSet.stream().sorted().toList();
        List<Long> removedSortedFinal = removedSet.stream().sorted().toList();
        return new HashtagApplyResult(new ArrayList<>(targetMap.values()), addedSortedFinal, removedSortedFinal);
    }

    public List<HashtagDisplayItem> findHashtagsByProductId(Long productId) {
        List<ProductHashtagEntity> rows = productHashtagRepository.findByProductId(productId);
        if (rows.isEmpty()) return List.of();
        List<Long> ids = rows.stream().map(ProductHashtagEntity::getHashtagId).toList();
        Map<Long, HashtagRepository.HashtagWithCount> idToHashtag = hashtagRepository.findWithPublicCountByIds(ids).stream()
                .collect(Collectors.toMap(HashtagRepository.HashtagWithCount::getId, h -> h));
        List<HashtagDisplayItem> out = new ArrayList<>(rows.size());
        for (ProductHashtagEntity r : rows) {
            HashtagRepository.HashtagWithCount h = idToHashtag.get(r.getHashtagId());
            if (h == null) continue;
            out.add(new HashtagDisplayItem(h.getName(), r.getDisplayName(),
                    String.valueOf(h.getProductCount() == null ? 0 : h.getProductCount())));
        }
        return out;
    }

    public record HashtagDisplayItem(String canonicalName, String displayName, String productCount) {}

    public Map<Long, List<HashtagDisplayItem>> findHashtagsByProductIds(List<Long> productIds) {
        if (productIds == null || productIds.isEmpty()) return Map.of();
        Map<Long, List<HashtagDisplayItem>> out = new HashMap<>();
        for (Long pid : productIds) {
            out.put(pid, findHashtagsByProductId(pid));
        }
        return out;
    }

    public List<HashtagDisplayItem> searchHashtags(String prefix, SearchMode mode, int limit) {
        if (prefix == null) return List.of();
        NormalizedHashtag norm = io.github.will413028.hawkr.product.domain.hashtag.HashtagNormalizer.normalize(prefix);
        if (norm == null) return List.of();
        int effectiveLimit = limit;
        if (effectiveLimit < 1) effectiveLimit = DEFAULT_SUGGEST_LIMIT;
        if (effectiveLimit > MAX_SUGGEST_LIMIT) effectiveLimit = MAX_SUGGEST_LIMIT;
        List<HashtagRepository.HashtagSuggestion> rows = (mode == SearchMode.CONTAIN)
                ? hashtagRepository.searchByContain(norm.canonical(), effectiveLimit)
                : hashtagRepository.searchByPrefix(norm.canonical(), effectiveLimit);
        List<HashtagDisplayItem> out = new ArrayList<>(rows.size());
        for (HashtagRepository.HashtagSuggestion r : rows) {
            out.add(new HashtagDisplayItem(r.getName(), "",
                    String.valueOf(r.getProductCount() == null ? 0 : r.getProductCount())));
        }
        return out;
    }

    public List<String> normalizeForFilter(List<String> rawHashtags) {
        if (rawHashtags == null || rawHashtags.isEmpty()) return Collections.emptyList();
        Set<String> dedup = new HashSet<>();
        for (String raw : rawHashtags) {
            NormalizedHashtag n = io.github.will413028.hawkr.product.domain.hashtag.HashtagNormalizer.normalize(raw);
            if (n != null) {
                dedup.add(n.canonical());
            }
        }
        return new ArrayList<>(dedup);
    }

}
