package io.github.will413028.hawkr.order.mq.dto;

import com.fasterxml.jackson.databind.JsonNode;

public record SellerSuspensionEventPayload(String eventType, Long suspensionId, Long accountId, String reasonCode, Long storeId) {
    public static SellerSuspensionEventPayload fromJson(JsonNode payload) {
        String eventType = textOrEmpty(payload, "event_type");
        Long suspensionId = parseLongOrNull(textOrEmpty(payload, "suspensionId"));
        Long accountId = parseLongOrNull(textOrEmpty(payload, "accountId"));
        String reasonCode = textOrEmpty(payload, "reasonCode");
        Long storeId = parseLongOrNull(textOrEmpty(payload, "store_id"));
        if (suspensionId == null || accountId == null || storeId == null) {
            return null;
        }
        return new SellerSuspensionEventPayload(eventType, suspensionId, accountId, reasonCode, storeId);
    }

    private static String textOrEmpty(JsonNode node, String key) {
        JsonNode v = node.get(key);
        return v == null || v.isNull() ? "" : v.asText("");
    }

    private static Long parseLongOrNull(String s) {
        if (s == null || s.isEmpty()) {
            return null;
        }
        try {
            return Long.parseLong(s);
        } catch (NumberFormatException e) {
            return null;
        }
    }
}
