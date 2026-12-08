package io.github.will413028.hawkr.product.dto.response;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.io.Serializable;
import java.time.LocalDateTime;

@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class ReviewPreviewDTO implements Serializable {
    private static final long serialVersionUID = 1L;

    private String reviewId;

    private Long buyerId;

    private String rating;

    private String content;

    private LocalDateTime createdAt;
}
