package io.github.will413028.hawkr.product.dto.request;

import com.fasterxml.jackson.annotation.JsonInclude;
import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.io.Serializable;

@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
@JsonInclude(JsonInclude.Include.NON_NULL)
public class InlineRunDTO implements Serializable {
    private static final long serialVersionUID = 1L;

    private String text;
    private Boolean bold;
    private Boolean italic;
    private Boolean underline;
    private String color;
    private String href;
}
