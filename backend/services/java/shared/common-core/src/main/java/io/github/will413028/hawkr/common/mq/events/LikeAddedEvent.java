package io.github.will413028.hawkr.common.mq.events;

import io.github.will413028.hawkr.common.mq.BaseEvent;
import io.github.will413028.hawkr.common.mq.MqConstants;
import lombok.AllArgsConstructor;
import lombok.Data;
import lombok.EqualsAndHashCode;
import lombok.NoArgsConstructor;
import lombok.experimental.SuperBuilder;

@Data
@SuperBuilder
@NoArgsConstructor
@AllArgsConstructor
@EqualsAndHashCode(callSuper = true)
public class LikeAddedEvent extends BaseEvent {
    private Long likeId;
    private Long likerId;
    private String likerName;
    private String targetType;
    private Long targetId;
    private Long targetOwnerId;

    public static LikeAddedEvent create(Long likeId, Long likerId, String likerName,
                                         String targetType, Long targetId, Long targetOwnerId) {
        LikeAddedEvent event = LikeAddedEvent.builder()
                .likeId(likeId)
                .likerId(likerId)
                .likerName(likerName)
                .targetType(targetType)
                .targetId(targetId)
                .targetOwnerId(targetOwnerId)
                .build();
        event.initializeEvent(MqConstants.EVENT_TYPE_LIKE_ADDED, "content-service");
        return event;
    }

    public boolean isPostLike() {
        return "POST".equals(targetType);
    }

    public boolean isCommentLike() {
        return "COMMENT".equals(targetType);
    }
}
