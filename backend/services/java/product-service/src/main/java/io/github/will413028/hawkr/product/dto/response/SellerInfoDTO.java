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
public class SellerInfoDTO implements Serializable {
    private static final long serialVersionUID = 1L;

    private Long storeId;

    private String name;

    private String rate;

    private String logoKey;

    private String address;

    private String city;

    private String district;

    private String storeCode;
}
