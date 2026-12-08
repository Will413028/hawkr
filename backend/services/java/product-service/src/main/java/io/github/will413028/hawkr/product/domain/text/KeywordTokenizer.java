package io.github.will413028.hawkr.product.domain.text;

import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Set;

public final class KeywordTokenizer {
    public static final int MAX_TOKENS = 5;

    private KeywordTokenizer() {}

    public static List<String> tokenize(String keyword) {
        if (keyword == null) {
            return List.of();
        }
        String trimmed = keyword.trim();
        if (trimmed.isEmpty()) {
            return List.of();
        }
        String[] parts = trimmed.split("\\s+");
        Set<String> dedup = new LinkedHashSet<>();
        for (String part : parts) {
            String t = part.trim().toLowerCase(Locale.ROOT);
            if (t.isEmpty()) continue;
            if (!hasMinLength(t)) continue;
            dedup.add(t);
            if (dedup.size() >= MAX_TOKENS) break;
        }
        return new ArrayList<>(dedup);
    }

    private static boolean hasMinLength(String token) {
        boolean hasAsciiAlnum = false;
        int cpCount = token.codePointCount(0, token.length());
        for (int i = 0; i < token.length(); ) {
            int cp = token.codePointAt(i);
            if ((cp >= '0' && cp <= '9') || (cp >= 'a' && cp <= 'z') || (cp >= 'A' && cp <= 'Z')) {
                hasAsciiAlnum = true;
                break;
            }
            i += Character.charCount(cp);
        }
        if (hasAsciiAlnum) {
            return cpCount >= 2;
        }
        return cpCount >= 1;
    }
}
