package io.github.will413028.hawkr.product.domain.text;

import io.github.will413028.hawkr.common.obs.log.ObsLogger;

import java.nio.charset.StandardCharsets;
import java.util.List;

public final class SearchableTextBuilder {
    public static final int MAX_BYTES = 8192;

    private static final ObsLogger log = ObsLogger.forClass(SearchableTextBuilder.class);

    private SearchableTextBuilder() {}

    public static String build(
            Long productId,
            String name,
            List<String> hashtagCanonicalNames,
            List<String> skuNames,
            String catL1Name,
            String catL2Name,
            String catL3Name,
            String pureDescription) {
        StringBuilder mandatory = new StringBuilder();
        appendIfNotEmpty(mandatory, name);
        if (hashtagCanonicalNames != null) {
            for (String h : hashtagCanonicalNames) appendIfNotEmpty(mandatory, h);
        }
        if (skuNames != null) {
            for (String s : skuNames) appendIfNotEmpty(mandatory, s);
        }
        appendIfNotEmpty(mandatory, catL1Name);
        appendIfNotEmpty(mandatory, catL2Name);
        appendIfNotEmpty(mandatory, catL3Name);

        String mandatoryPart = mandatory.toString();
        int mandatoryBytes = mandatoryPart.getBytes(StandardCharsets.UTF_8).length;

        String pureDesc = pureDescription == null ? "" : pureDescription.trim();
        if (pureDesc.isEmpty()) {
            return mandatoryPart;
        }

        int reserved = mandatoryBytes + (mandatoryBytes > 0 ? 1 : 0);
        int budget = MAX_BYTES - reserved;
        if (budget <= 0) {
            return mandatoryPart;
        }

        byte[] descBytes = pureDesc.getBytes(StandardCharsets.UTF_8);
        if (descBytes.length <= budget) {
            return mandatoryPart.isEmpty() ? pureDesc : mandatoryPart + " " + pureDesc;
        }

        String truncated = truncateToByteBudget(pureDesc, budget);
        int truncatedBytes = truncated.getBytes(StandardCharsets.UTF_8).length;
        log.info("searchableTextTruncated",
                "product_id=" + productId
                        + ", original_bytes=" + descBytes.length
                        + ", truncated_bytes=" + truncatedBytes
                        + ", removed_bytes=" + (descBytes.length - truncatedBytes));
        return mandatoryPart.isEmpty() ? truncated : mandatoryPart + " " + truncated;
    }

    private static void appendIfNotEmpty(StringBuilder sb, String s) {
        if (s == null) return;
        String t = s.trim();
        if (t.isEmpty()) return;
        if (sb.length() > 0) sb.append(' ');
        sb.append(t);
    }

    private static String truncateToByteBudget(String s, int byteBudget) {
        if (byteBudget <= 0) return "";
        byte[] bytes = s.getBytes(StandardCharsets.UTF_8);
        if (bytes.length <= byteBudget) return s;
        int lo = 0;
        int hi = s.length();
        while (lo < hi) {
            int mid = (lo + hi + 1) >>> 1;
            int b = s.substring(0, mid).getBytes(StandardCharsets.UTF_8).length;
            if (b <= byteBudget) lo = mid;
            else hi = mid - 1;
        }
        return s.substring(0, lo);
    }
}
