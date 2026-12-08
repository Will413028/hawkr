package io.github.will413028.hawkr.product.domain.hashtag;

import java.text.Normalizer;
import java.util.Locale;

public final class HashtagNormalizer {
    private HashtagNormalizer() {}

    public static NormalizedHashtag normalize(String raw) {
        if (raw == null) {
            return null;
        }
        String trimmed = raw.trim();
        if (trimmed.isEmpty()) {
            return null;
        }
        String stripped = stripLeadingHash(trimmed);
        if (stripped.isEmpty()) {
            return null;
        }
        String nfc = Normalizer.normalize(stripped, Normalizer.Form.NFC);
        String canonical = nfc.toLowerCase(Locale.ROOT);
        return new NormalizedHashtag(canonical, nfc);
    }

    private static String stripLeadingHash(String s) {
        int i = 0;
        while (i < s.length() && s.charAt(i) == '#') {
            i++;
        }
        return s.substring(i);
    }
}
