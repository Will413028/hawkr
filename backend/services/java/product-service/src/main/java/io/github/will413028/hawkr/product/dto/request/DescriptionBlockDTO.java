package io.github.will413028.hawkr.product.dto.request;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.io.Serializable;

@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class DescriptionBlockDTO implements Serializable {
    private static final long serialVersionUID = 1L;

    private String type;

    private String id;

    private String content;

    private String styleJson;

    private String stagedToken;

    private String assetId;

    private String objectKey;

    private String url;

    private Integer width;

    private Integer height;

    private String alt;

    private java.util.List<InlineRunDTO> runs;

    private String tableJson;

    private String listJson;
}
