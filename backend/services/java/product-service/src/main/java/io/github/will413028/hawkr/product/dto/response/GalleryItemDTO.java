package io.github.will413028.hawkr.product.dto.response;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.io.Serializable;

@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class GalleryItemDTO implements Serializable {
    private static final long serialVersionUID = 1L;

    private String assetId;

    private String objectKey;
}
