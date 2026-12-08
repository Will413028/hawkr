package io.github.will413028.hawkr.product.dto.request;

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
public class ProductDescriptionDTO implements Serializable {
    private static final long serialVersionUID = 1L;

    private String version;

    private List<DescriptionBlockDTO> blocks;
}
