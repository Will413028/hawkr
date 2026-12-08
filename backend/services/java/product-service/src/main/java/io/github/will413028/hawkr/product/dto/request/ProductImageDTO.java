package io.github.will413028.hawkr.product.dto.request;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class ProductImageDTO {
    private String id;

    private String stagedToken;

    private String assetId;

    public boolean isNewImage() {
        return stagedToken != null && !stagedToken.isBlank();
    }

    public boolean isExistingImage() {
        return assetId != null && !assetId.isBlank();
    }
}
