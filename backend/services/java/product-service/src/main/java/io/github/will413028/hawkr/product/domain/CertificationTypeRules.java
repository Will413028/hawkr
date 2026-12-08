package io.github.will413028.hawkr.product.domain;

import io.github.will413028.hawkr.common.utils.code.CertificationType;

public final class CertificationTypeRules {
    private CertificationTypeRules() {
    }

    public static boolean isVerifiable(CertificationType type) {
        return type == CertificationType.ORGANIC
                || type == CertificationType.TAP
                || type == CertificationType.CAS;
    }
}
