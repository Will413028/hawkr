package io.github.will413028.hawkr.order.entity;

import lombok.AllArgsConstructor;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.util.List;

@Data
@NoArgsConstructor
@AllArgsConstructor
public class ReviewSnapshot {
    private Integer rating;

    private String content;

    private List<String> imageKeys;

    private String createdAt;
}
