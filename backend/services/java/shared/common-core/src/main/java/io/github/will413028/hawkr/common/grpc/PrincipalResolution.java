package io.github.will413028.hawkr.common.grpc;

import java.util.Collection;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;

public record PrincipalResolution(Map<Long, Long> principals, Set<Long> unresolvedIds) {
    private static final Logger LOG = LoggerFactory.getLogger(PrincipalResolution.class);

    private static final PrincipalResolution EMPTY =
            new PrincipalResolution(Map.of(), Set.of());

    public PrincipalResolution {
        principals = (principals == null) ? Map.of() : Map.copyOf(principals);
        unresolvedIds = (unresolvedIds == null) ? Set.of() : Set.copyOf(unresolvedIds);
    }

    public static PrincipalResolution empty() {
        return EMPTY;
    }

    public static PrincipalResolution of(Map<Long, Long> principals, Collection<Long> unresolvedIds) {
        return new PrincipalResolution(
                principals,
                unresolvedIds == null ? Set.of() : new LinkedHashSet<>(unresolvedIds));
    }

    public static PrincipalResolution allResolved(Map<Long, Long> principals) {
        return new PrincipalResolution(principals, Set.of());
    }

    public long principalOrZero(Long id, String idKind) {
        if (isUnresolved(id)) {
            LOG.warn("PrincipalResolution.unresolved：{}={} 沒有解析到存活的帳號（已關閉、不存在或回應沒有它），收件人帶 0（略過該收件人）",
                    idKind, id);
            return 0L;
        }
        return principals.get(id);
    }

    public boolean isUnresolved(Long id) {
        if (id == null || unresolvedIds.contains(id)) {
            return true;
        }
        Long principal = principals.get(id);
        return principal == null || principal <= 0L;
    }

    public long requireResolved(Long id, String idKind) {
        if (isUnresolved(id)) {
            throw new UnresolvedPrincipalException(idKind, List.of(id == null ? 0L : id));
        }
        return principals.get(id);
    }

    public Map<Long, Long> requireAllResolved(Collection<Long> ids, String idKind) {
        if (ids == null || ids.isEmpty()) {
            return Map.of();
        }
        List<Long> unresolved = ids.stream()
                .filter(this::isUnresolved)
                .map(id -> id == null ? 0L : id)
                .distinct()
                .toList();
        if (!unresolved.isEmpty()) {
            throw new UnresolvedPrincipalException(idKind, unresolved);
        }
        Map<Long, Long> resolved = new LinkedHashMap<>();
        for (Long id : ids) {
            resolved.put(id, principals.get(id));
        }
        return Collections.unmodifiableMap(resolved);
    }
}
