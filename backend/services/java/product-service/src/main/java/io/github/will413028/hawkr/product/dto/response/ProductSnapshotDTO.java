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
public class ProductSnapshotDTO implements Serializable {
    private static final long serialVersionUID = 1L;

    private String productId;

    private boolean found;

    private Long version;

    private String status;

    private String name;

    private ProductDetailDTO detail;
}
