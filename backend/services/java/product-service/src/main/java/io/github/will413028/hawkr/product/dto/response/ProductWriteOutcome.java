package io.github.will413028.hawkr.product.dto.response;

import java.util.List;

public record ProductWriteOutcome(ProductDetailDTO detail,
                                  List<CertificationWarningDTO> certificationWarnings) {
    public static ProductWriteOutcome of(ProductDetailDTO detail,
                                         List<CertificationWarningDTO> warnings) {
        return new ProductWriteOutcome(detail, warnings == null ? List.of() : warnings);
    }
}
