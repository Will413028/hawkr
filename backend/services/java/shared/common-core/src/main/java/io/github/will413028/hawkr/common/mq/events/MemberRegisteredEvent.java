package io.github.will413028.hawkr.common.mq.events;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

import io.github.will413028.hawkr.common.utils.DateTimeUtils;

import java.io.Serializable;
import java.time.LocalDateTime;

@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class MemberRegisteredEvent implements Serializable {
    private static final long serialVersionUID = 1L;

    private String eventId;

    private Long userId;

    private String nickname;

    private String userDisplayId;

    private String mobile;

    private String email;

    private String avatarUrl;

    private Integer userType;

    private LocalDateTime registeredAt;

    private LocalDateTime eventTime;

    public boolean isSellerType() {
        return userType != null && userType == 2;
    }

    public static MemberRegisteredEvent create(
            Long userId,
            String nickname,
            String mobile,
            String email,
            Integer userType,
            String userDisplayId) {
        return MemberRegisteredEvent.builder()
                .eventId(java.util.UUID.randomUUID().toString())
                .userId(userId)
                .nickname(nickname)
                .mobile(mobile)
                .email(email)
                .userType(userType)
                .userDisplayId(userDisplayId)
                .registeredAt(DateTimeUtils.nowUtc())
                .eventTime(DateTimeUtils.nowUtc())
                .build();
    }
}
