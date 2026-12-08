package io.github.will413028.hawkr.common.mq;

import com.fasterxml.jackson.core.type.TypeReference;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;

import java.nio.charset.StandardCharsets;
import java.util.Collections;
import java.util.Map;

public record PayUniWebhookEnvelope(
    String eventId,
    String provider,
    String webhookType,
    String merId,
    String eventKey,
    String occurredAt,
    Map<String, String> payload,
    Map<String, String> meta
) {
    private static final ObjectMapper MAPPER = new ObjectMapper();
    private static final TypeReference<Map<String, String>> MAP_TYPE = new TypeReference<>() {};

    public static PayUniWebhookEnvelope parse(byte[] body) {
        if (body == null || body.length == 0) {
            throw new IllegalArgumentException("Webhook MQ 消息 body 不得為空");
        }

        try {
            JsonNode root = MAPPER.readTree(new String(body, StandardCharsets.UTF_8));

            if (root.has("event_id")) {
                String eventId = root.path("event_id").asText("");
                String provider = root.path("provider").asText("");
                String webhookType = root.path("webhook_type").asText("");
                String merId = root.path("mer_id").asText("");
                String eventKey = root.path("event_key").asText("");
                String occurredAt = root.path("occurred_at").asText("");

                JsonNode payloadNode = root.path("payload");
                Map<String, String> payload = payloadNode.isMissingNode() || payloadNode.isNull()
                        ? Collections.emptyMap()
                        : MAPPER.convertValue(payloadNode, MAP_TYPE);

                JsonNode metaNode = root.path("meta");
                Map<String, String> meta = metaNode.isMissingNode() || metaNode.isNull()
                        ? Collections.emptyMap()
                        : MAPPER.convertValue(metaNode, MAP_TYPE);

                return new PayUniWebhookEnvelope(eventId, provider, webhookType, merId, eventKey, occurredAt, payload, meta);
            } else {
                Map<String, String> payload = MAPPER.convertValue(root, MAP_TYPE);
                return new PayUniWebhookEnvelope("", "", "", "", "", "", payload, Collections.emptyMap());
            }
        } catch (IllegalArgumentException e) {
            throw e;
        } catch (Exception e) {
            throw new RuntimeException("解析 Webhook Envelope 失敗: " + e.getMessage(), e);
        }
    }

    public String payloadField(String fieldName) {
        return payload != null ? payload.getOrDefault(fieldName, "") : "";
    }
}
