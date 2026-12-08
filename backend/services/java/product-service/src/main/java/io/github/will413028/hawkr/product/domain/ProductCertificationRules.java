package io.github.will413028.hawkr.product.domain;

import io.github.will413028.hawkr.common.utils.code.CertificationType;
import io.github.will413028.hawkr.common.utils.code.ProductCertificationSource;
import io.github.will413028.hawkr.common.utils.code.ProductCertificationStatus;
import io.github.will413028.hawkr.product.service.GovCertificationService;

import java.util.Map;
import java.util.Set;

public final class ProductCertificationRules {
    private ProductCertificationRules() {
    }

    private static final Map<String, Set<String>> LEGAL_TRANSITIONS = Map.of(
            ProductCertificationStatus.SUBMITTED.value(), Set.of(
                    ProductCertificationStatus.APPROVED.value(),
                    ProductCertificationStatus.REJECTED.value(),
                    ProductCertificationStatus.WITHDRAWN.value(),
                    ProductCertificationStatus.SUPERSEDED.value()),
            ProductCertificationStatus.APPROVED.value(), Set.of(
                    ProductCertificationStatus.SUPERSEDED.value(),
                    ProductCertificationStatus.WITHDRAWN.value(),
                    ProductCertificationStatus.REVOKED.value()));

    public static boolean isLegalTransition(String fromStatus, String toStatus) {
        if (fromStatus == null || toStatus == null) {
            return false;
        }
        return LEGAL_TRANSITIONS.getOrDefault(fromStatus, Set.of()).contains(toStatus);
    }

    public static boolean isAutoApprovable(CertificationType type) {
        return type == CertificationType.ORGANIC || type == CertificationType.TAP;
    }

    public static String actorRoleForSource(String source) {
        if (ProductCertificationSource.SELLER.value().equals(source)) {
            return ACTOR_SELLER;
        }
        if (ProductCertificationSource.DELEGATED_ADMIN.value().equals(source)) {
            return ACTOR_ADMIN;
        }
        return ACTOR_SYSTEM;
    }

    public static final String ACTOR_SYSTEM = "SYSTEM";
    public static final String ACTOR_SELLER = "SELLER";
    public static final String ACTOR_ADMIN = "ADMIN";

    public static String normalizeCertNo(CertificationType type, String rawCertNo) {
        if (type == null) {
            return null;
        }
        if (CertificationTypeRules.isVerifiable(type)) {
            return GovCertificationService.isValidCertNo(rawCertNo) ? rawCertNo : null;
        }
        if (rawCertNo == null) {
            return null;
        }
        String normalized = rawCertNo.trim();
        if (normalized.isEmpty()) {
            return null;
        }
        if (normalized.codePointCount(0, normalized.length())
                > GovCertificationService.CERT_NO_MAX_LENGTH) {
            return null;
        }
        for (int i = 0; i < normalized.length(); ) {
            int cp = normalized.codePointAt(i);
            if (Character.isISOControl(cp) || cp == '<' || cp == '>') {
                return null;
            }
            i += Character.charCount(cp);
        }
        return normalized;
    }
}
