package io.github.will413028.hawkr.product.domain.text;

import io.github.will413028.hawkr.product.entity.ProductEntity;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;

import java.util.List;

public final class DescriptionTextExtractor {
    private static final ObjectMapper MAPPER = new ObjectMapper();

    private DescriptionTextExtractor() {}

    public static String extract(ProductEntity.ProductDescription description) {
        if (description == null || description.getBlocks() == null || description.getBlocks().isEmpty()) {
            return "";
        }
        StringBuilder sb = new StringBuilder();
        for (ProductEntity.DescriptionBlock block : description.getBlocks()) {
            if (block == null || block.getType() == null) continue;
            switch (block.getType()) {
                case "text" -> appendRunsOrContent(sb, block.getRuns(), block.getContent());
                case "table" -> appendTable(sb, block.getTableJson());
                case "list" -> appendList(sb, block.getListJson());
                case "image" -> appendFragment(sb, block.getAlt());
                default -> {  }
            }
        }
        return sb.toString().trim();
    }

    private static void appendRunsOrContent(StringBuilder sb, List<ProductEntity.InlineRun> runs, String content) {
        if (runs != null && !runs.isEmpty()) {
            for (ProductEntity.InlineRun run : runs) {
                if (run != null) appendFragment(sb, run.getText());
            }
        } else {
            appendFragment(sb, content);
        }
    }

    private static void appendTable(StringBuilder sb, String tableJson) {
        if (tableJson == null || tableJson.isBlank()) return;
        try {
            JsonNode root = MAPPER.readTree(tableJson);
            JsonNode rows = root.path("rows");
            if (!rows.isArray()) return;
            for (JsonNode row : rows) {
                if (!row.isArray()) continue;
                for (JsonNode cell : row) {
                    JsonNode cellRuns = cell.path("runs");
                    if (!cellRuns.isArray()) continue;
                    for (JsonNode run : cellRuns) {
                        appendFragment(sb, run.path("text").asText(null));
                    }
                }
            }
        } catch (Exception e) {
        }
    }

    private static void appendList(StringBuilder sb, String listJson) {
        if (listJson == null || listJson.isBlank()) return;
        try {
            JsonNode root = MAPPER.readTree(listJson);
            JsonNode items = root.path("items");
            if (!items.isArray()) return;
            for (JsonNode item : items) {
                JsonNode itemRuns = item.path("runs");
                if (!itemRuns.isArray()) continue;
                for (JsonNode run : itemRuns) {
                    appendFragment(sb, run.path("text").asText(null));
                }
            }
        } catch (Exception e) {
        }
    }

    private static void appendFragment(StringBuilder sb, String raw) {
        if (raw == null) return;
        String t = raw.trim();
        if (t.isEmpty()) return;
        if (sb.length() > 0) sb.append(' ');
        sb.append(t);
    }
}
