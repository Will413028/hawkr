package io.github.will413028.hawkr.product.domain.hashtag;

import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.product.exception.ProductBusinessException;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

public final class HashtagInputValidator {
    public static final int MAX_HASHTAGS_PER_PRODUCT = 10;

    public static final int MAX_HASHTAG_LENGTH = 40;

    private HashtagInputValidator() {}

    public static List<NormalizedHashtag> requireHashtagSet(List<String> rawList) {
        if (rawList == null || rawList.isEmpty()) {
            return List.of();
        }
        Map<String, NormalizedHashtag> dedup = new LinkedHashMap<>();
        for (String raw : rawList) {
            NormalizedHashtag norm = HashtagNormalizer.normalize(raw);
            if (norm == null) {
                throw new ProductBusinessException(
                        GrpcResponseCode.HASHTAG_EMPTY_AFTER_NORMALIZE,
                        GrpcResponseCode.HASHTAG_EMPTY_AFTER_NORMALIZE.message());
            }
            String canonical = norm.canonical();
            requireValidChars(canonical);
            requireValidLength(canonical);
            dedup.putIfAbsent(canonical, norm);
        }
        if (dedup.size() > MAX_HASHTAGS_PER_PRODUCT) {
            throw new ProductBusinessException(
                    GrpcResponseCode.HASHTAG_COUNT_EXCEEDED,
                    GrpcResponseCode.HASHTAG_COUNT_EXCEEDED.message());
        }
        return new ArrayList<>(dedup.values());
    }

    private static void requireValidChars(String canonical) {
        int n = canonical.length();
        int i = 0;
        while (i < n) {
            int cp = canonical.codePointAt(i);
            if (!isAllowedCodePoint(cp)) {
                throw new ProductBusinessException(
                        GrpcResponseCode.HASHTAG_INVALID_CHAR,
                        GrpcResponseCode.HASHTAG_INVALID_CHAR.message());
            }
            i += Character.charCount(cp);
        }
    }

    private static void requireValidLength(String canonical) {
        int codePointCount = canonical.codePointCount(0, canonical.length());
        if (codePointCount < 1 || codePointCount > MAX_HASHTAG_LENGTH) {
            throw new ProductBusinessException(
                    GrpcResponseCode.HASHTAG_LENGTH_EXCEEDED,
                    GrpcResponseCode.HASHTAG_LENGTH_EXCEEDED.message());
        }
    }

    private static boolean isAllowedCodePoint(int cp) {
        if ((cp >= '0' && cp <= '9') || (cp >= 'a' && cp <= 'z') || (cp >= 'A' && cp <= 'Z')) {
            return true;
        }
        Character.UnicodeBlock block = Character.UnicodeBlock.of(cp);
        if (block == null) return false;
        return block == Character.UnicodeBlock.CJK_UNIFIED_IDEOGRAPHS
                || block == Character.UnicodeBlock.CJK_UNIFIED_IDEOGRAPHS_EXTENSION_A
                || block == Character.UnicodeBlock.CJK_UNIFIED_IDEOGRAPHS_EXTENSION_B
                || block == Character.UnicodeBlock.CJK_UNIFIED_IDEOGRAPHS_EXTENSION_C
                || block == Character.UnicodeBlock.CJK_UNIFIED_IDEOGRAPHS_EXTENSION_D
                || block == Character.UnicodeBlock.CJK_UNIFIED_IDEOGRAPHS_EXTENSION_E
                || block == Character.UnicodeBlock.CJK_UNIFIED_IDEOGRAPHS_EXTENSION_F
                || block == Character.UnicodeBlock.CJK_COMPATIBILITY_IDEOGRAPHS
                || block == Character.UnicodeBlock.CJK_COMPATIBILITY_IDEOGRAPHS_SUPPLEMENT;
    }
}
