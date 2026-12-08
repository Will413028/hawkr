package io.github.will413028.hawkr.product.dto.response;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.io.Serializable;
import java.util.List;

@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class ProductListResultDTO implements Serializable {
    private static final long serialVersionUID = 1L;

    private List<ProductListItemDTO> products;

    private long total;

    private int page;

    private int pageSize;
}
