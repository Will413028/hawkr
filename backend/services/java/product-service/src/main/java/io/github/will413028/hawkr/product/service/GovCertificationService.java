package io.github.will413028.hawkr.product.service;

import io.github.will413028.hawkr.common.utils.code.CertificationType;
import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.common.obs.log.ObsLogger;
import io.github.will413028.hawkr.common.utils.DateTimeUtils;
import io.github.will413028.hawkr.product.config.GovApiProperties;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.fasterxml.jackson.databind.node.ArrayNode;
import com.fasterxml.jackson.databind.node.ObjectNode;
import org.springframework.dao.DataAccessException;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.stereotype.Service;

import java.net.ConnectException;
import java.net.URI;
import java.net.UnknownHostException;
import java.net.http.HttpClient;
import java.net.http.HttpConnectTimeoutException;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.time.LocalDate;
import java.time.ZoneId;
import java.time.format.DateTimeFormatter;
import java.time.temporal.ChronoUnit;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.concurrent.TimeUnit;
import java.util.regex.Pattern;

@Service
public class GovCertificationService {
    private static final ObsLogger log = ObsLogger.forClass(GovCertificationService.class);

    private static final String CACHE_PREFIX = "gov:certv2:";

    private static final String CIRCUIT_PREFIX = "gov:cert:circuit:";
    private static final long CIRCUIT_TTL_SECONDS = 60;

    static final int MAX_EXCERPT_ROWS = 20;

    static final int MAX_NESTED_ITEMS = 5;

    private static final int MAX_PRODUCT_SUMMARY_ITEMS = 20;
    private static final int MAX_PRODUCT_SUMMARY_LENGTH = 500;

    private static final Set<String> TAP_DROP_FIELDS =
            Set.of("TraceCodelist", "StoreInfo", "ParentTraceCode");

    private static final Set<String> TAP_NESTED_ARRAYS =
            Set.of("OperationDetail", "ResumeDetail", "ProcessDetail", "CertificateDetail");

    private static final DateTimeFormatter GOV_DATE = DateTimeFormatter.ofPattern("yyyy/MM/dd");

    private static final ZoneId GOV_DATA_ZONE = DateTimeUtils.TAIWAN_ZONE;

    public static final int CERT_NO_MAX_LENGTH = 64;

    private static final Pattern CERT_NO_PATTERN =
            Pattern.compile("^[A-Za-z0-9_-]{1," + CERT_NO_MAX_LENGTH + "}$");

    private final GovApiProperties govApiProperties;
    private final StringRedisTemplate redisTemplate;
    private final HttpClient httpClient;
    private final ObjectMapper objectMapper;

    private final Clock clock;

    public GovCertificationService(GovApiProperties govApiProperties,
                                   StringRedisTemplate redisTemplate) {
        this.govApiProperties = govApiProperties;
        this.redisTemplate = redisTemplate;
        this.objectMapper = new ObjectMapper();
        this.clock = Clock.systemUTC();
        this.httpClient = HttpClient.newBuilder()
                .connectTimeout(Duration.ofMillis(govApiProperties.getConnectTimeout()))
                .build();
    }

    public enum Validity {
        VALID, EXPIRED, TERMINATED, SUSPENDED, NOT_FOUND, UNKNOWN
    }

    public record GovVerifyResult(
            String certType,
            String certNo,
            String queriedAt,
            boolean found,
            Validity validity,
            String statusRaw,
            String expiresOn,
            String holderName,
            String holderAddress,
            String issuerName,
            String productSummary,
            int matchedCount,
            JsonNode rawExcerpt
    ) {
        public boolean exists() {
            return found && validity == Validity.VALID;
        }
    }

    public static boolean isValidCertNo(String certNo) {
        return certNo != null && CERT_NO_PATTERN.matcher(certNo).matches();
    }

    public static boolean isOnlineVerifiable(CertificationType certType) {
        return certType == CertificationType.ORGANIC
                || certType == CertificationType.TAP
                || certType == CertificationType.CAS;
    }

    public boolean verify(String certNo, CertificationType certType) {
        return verifyDetailed(certNo, certType).exists();
    }

    public GovVerifyResult verifyDetailed(String certNo, CertificationType certType) {
        return doVerify(certNo, certType, false, false);
    }

    public GovVerifyResult verifyDetailedForBackground(String certNo, CertificationType certType) {
        return doVerify(certNo, certType, true, false);
    }

    public GovVerifyResult verifyDetailedForceRefresh(String certNo, CertificationType certType) {
        return doVerify(certNo, certType, true, true);
    }

    public GovVerifyResult readCachedResult(String certNo, CertificationType certType) {
        if (certType == null || !isOnlineVerifiable(certType) || !isValidCertNo(certNo)) {
            return null;
        }
        try {
            String cached = redisTemplate.opsForValue().get(buildCacheKey(certType, certNo));
            return cached == null ? null : fromCacheJson(cached);
        } catch (DataAccessException e) {
            log.warn("cacheUnavailable", "Redis 失聯，認證查驗快取讀取略過: " + e.getMessage());
            return null;
        }
    }

    private GovVerifyResult doVerify(String certNo, CertificationType certType,
                                     boolean background, boolean bypassResultCache) {
        if (!isValidCertNo(certNo)) {
            throw new IllegalArgumentException("認證編號格式不正確");
        }

        String cacheKey = buildCacheKey(certType, certNo);
        String circuitKey = CIRCUIT_PREFIX + certType.code();

        try {
            if (!bypassResultCache) {
                String cached = redisTemplate.opsForValue().get(cacheKey);
                if (cached != null) {
                    GovVerifyResult hit = fromCacheJson(cached);
                    if (hit != null) {
                        log.info("cacheHit", "認證查驗快取命中: type=" + certType.value()
                                + ", certNo=" + certNo + ", validity=" + hit.validity());
                        return hit;
                    }
                }
            }

            if (!background) {
                String circuit = redisTemplate.opsForValue().get(circuitKey);
                if (circuit != null) {
                    log.warn("circuitOpen", "上游政府 API circuit breaker 短路命中: type=" + certType.value());
                    throw new GovApiUnavailableException(GrpcResponseCode.GOV_CERT_API_UNAVAILABLE.message());
                }
            }
        } catch (DataAccessException e) {
            log.warn("cacheUnavailable", "Redis 失聯，認證查驗略過快取/circuit 直打政府 API: " + e.getMessage());
        }

        String url = buildGovApiUrl(certType, certNo);
        long readTimeout = background
                ? govApiProperties.getBackgroundReadTimeout()
                : govApiProperties.getReadTimeout();
        log.info("apiCall", "呼叫政府 API: type=" + certType.value() + ", certNo=" + certNo
                + ", background=" + background + ", forceRefresh=" + bypassResultCache
                + ", readTimeoutMs=" + readTimeout);

        try {
            HttpRequest request = HttpRequest.newBuilder()
                    .uri(URI.create(url))
                    .timeout(Duration.ofMillis(readTimeout))
                    .GET()
                    .build();

            HttpResponse<String> response = httpClient.send(request, HttpResponse.BodyHandlers.ofString());

            int status = response.statusCode();
            if (status != 200) {
                log.error("apiError", "政府 API 回應異常: type=" + certType.value() + ", status=" + status);
                openCircuit(circuitKey, background);
                throw new GovApiUnavailableException(GrpcResponseCode.GOV_CERT_API_UNAVAILABLE.message());
            }

            GovVerifyResult result = parseDetailed(certType, certNo, response.body());

            writeCache(cacheKey, result);

            log.info("result", "認證查驗結果: type=" + certType.value() + ", certNo=" + certNo
                    + ", found=" + result.found() + ", validity=" + result.validity()
                    + ", matched=" + result.matchedCount());
            return result;

        } catch (GovApiUnavailableException | GovApiResponseException e) {
            throw e;
        } catch (HttpConnectTimeoutException | ConnectException | UnknownHostException e) {
            log.error("connectFail", "政府 API 連線失敗: type=" + certType.value() + ", certNo=" + certNo + ", cause=" + e.getClass().getSimpleName());
            openCircuit(circuitKey, background);
            throw new GovApiUnavailableException(GrpcResponseCode.GOV_CERT_API_UNAVAILABLE.message());
        } catch (java.net.http.HttpTimeoutException e) {
            log.error("timeout", "政府 API 讀取超時: type=" + certType.value() + ", certNo=" + certNo);
            openCircuit(circuitKey, background);
            throw new GovApiUnavailableException(GrpcResponseCode.GOV_CERT_API_UNAVAILABLE.message());
        } catch (Exception e) {
            log.error("error", "政府 API 呼叫失敗: type=" + certType.value() + ", certNo=" + certNo + ", cause=" + e.getClass().getSimpleName());
            openCircuit(circuitKey, background);
            throw new GovApiUnavailableException(GrpcResponseCode.GOV_CERT_API_UNAVAILABLE.message());
        }
    }

    private void openCircuit(String circuitKey, boolean background) {
        if (background) {
            return;
        }
        try {
            redisTemplate.opsForValue().set(circuitKey, "1", CIRCUIT_TTL_SECONDS, TimeUnit.SECONDS);
        } catch (Exception ex) {
            log.warn("circuitSetFail", "circuit breaker 寫入失敗: " + ex.getMessage());
        }
    }

    private GovVerifyResult parseDetailed(CertificationType certType, String certNo, String body) {
        JsonNode root;
        try {
            root = objectMapper.readTree(body);
        } catch (Exception e) {
            log.error("parseError", "政府 API 回應格式異常: type=" + certType.value(), e);
            throw new GovApiResponseException(GrpcResponseCode.GOV_CERT_API_RESPONSE_INVALID.message());
        }

        JsonNode rs = root == null ? null : root.get("RS");
        if (rs == null || !"OK".equals(rs.asText())) {
            log.error("govApiNotOk", "政府 API 回報非 OK，視為不可用（不得判為查無）: type="
                    + certType.value() + ", rs=" + (rs == null ? "<missing>" : rs.asText()));
            throw new GovApiUnavailableException(GrpcResponseCode.GOV_CERT_API_UNAVAILABLE.message());
        }

        JsonNode data = root.get("Data");
        if (data == null || !data.isArray()) {
            log.error("parseError", "政府 API 回應缺少 Data 陣列: type=" + certType.value());
            throw new GovApiResponseException(GrpcResponseCode.GOV_CERT_API_RESPONSE_INVALID.message());
        }

        int matchedCount = data.size();
        if (matchedCount == 0) {
            return new GovVerifyResult(certType.value(), certNo, nowIso(), false, Validity.NOT_FOUND,
                    null, null, null, null, null, null, 0, objectMapper.createArrayNode());
        }

        String echoField = echoFieldOf(certType);
        for (JsonNode row : data) {
            JsonNode echo = row == null ? null : row.get(echoField);
            String echoValue = echo == null ? null : echo.asText("");
            if (echoValue == null || !certNo.trim().equalsIgnoreCase(echoValue.trim())) {
                log.error("echoMismatch", "政府 API 回傳列的編號與送查編號不符，視為不可用: type="
                        + certType.value() + ", field=" + echoField + ", certNo=" + certNo
                        + ", matched=" + matchedCount);
                throw new GovApiUnavailableException(GrpcResponseCode.GOV_CERT_API_UNAVAILABLE.message());
            }
        }

        JsonNode best = null;
        Validity bestValidity = null;
        for (JsonNode row : data) {
            Validity v = deriveRowValidity(certType, row);
            if (bestValidity == null || rank(v) < rank(bestValidity)) {
                bestValidity = v;
                best = row;
            }
        }

        return new GovVerifyResult(
                certType.value(),
                certNo,
                nowIso(),
                true,
                bestValidity,
                certType == CertificationType.ORGANIC ? text(best, "Status") : null,
                normalizeDate(text(best, expiryFieldOf(certType))),
                text(best, holderNameFieldOf(certType)),
                text(best, holderAddressFieldOf(certType)),
                issuerNameFieldOf(certType) == null ? null : text(best, issuerNameFieldOf(certType)),
                buildProductSummary(certType, data),
                matchedCount,
                buildExcerpt(certType, data));
    }

    private Validity deriveRowValidity(CertificationType certType, JsonNode row) {
        switch (certType) {
            case ORGANIC: {
                String status = text(row, "Status");
                if (status == null) {
                    return Validity.UNKNOWN;
                }
                switch (status) {
                    case "通過":
                        return notExpired(text(row, "EffectiveDate"));
                    case "結束":
                    case "終止":
                        return Validity.TERMINATED;
                    case "暫終":
                        return Validity.SUSPENDED;
                    default:
                        return Validity.UNKNOWN;
                }
            }
            case TAP:
                return notExpired(text(row, "ValidDate"));
            case CAS:
                return Validity.VALID;
            default:
                return Validity.UNKNOWN;
        }
    }

    private Validity notExpired(String raw) {
        LocalDate d = parseGovDate(raw);
        if (d == null) {
            return Validity.UNKNOWN;
        }
        LocalDate today = LocalDate.ofInstant(clock.instant(), GOV_DATA_ZONE);
        return d.isBefore(today) ? Validity.EXPIRED : Validity.VALID;
    }

    private static int rank(Validity v) {
        switch (v) {
            case VALID: return 0;
            case SUSPENDED: return 1;
            case EXPIRED: return 2;
            case TERMINATED: return 3;
            default: return 4;
        }
    }

    private ArrayNode buildExcerpt(CertificationType certType, JsonNode data) {
        ArrayNode out = objectMapper.createArrayNode();
        int rows = Math.min(data.size(), MAX_EXCERPT_ROWS);
        for (int i = 0; i < rows; i++) {
            JsonNode row = data.get(i);
            if (row == null || !row.isObject()) {
                continue;
            }
            ObjectNode copy = row.deepCopy();
            if (certType == CertificationType.TAP) {
                for (String drop : TAP_DROP_FIELDS) {
                    copy.remove(drop);
                }
                for (String arrayField : TAP_NESTED_ARRAYS) {
                    JsonNode nested = copy.get(arrayField);
                    if (nested != null && nested.isArray() && nested.size() > MAX_NESTED_ITEMS) {
                        ArrayNode trimmed = objectMapper.createArrayNode();
                        for (int j = 0; j < MAX_NESTED_ITEMS; j++) {
                            trimmed.add(nested.get(j));
                        }
                        copy.set(arrayField, trimmed);
                    }
                }
            }
            out.add(copy);
        }
        return out;
    }

    private String buildProductSummary(CertificationType certType, JsonNode data) {
        Set<String> parts = new LinkedHashSet<>();
        for (JsonNode row : data) {
            for (String field : productFieldsOf(certType)) {
                String v = text(row, field);
                if (v != null) {
                    parts.add(v);
                }
            }
            if (parts.size() >= MAX_PRODUCT_SUMMARY_ITEMS) {
                break;
            }
        }
        if (parts.isEmpty()) {
            return null;
        }
        List<String> capped = new ArrayList<>(parts).subList(0, Math.min(parts.size(), MAX_PRODUCT_SUMMARY_ITEMS));
        String joined = String.join("、", capped);
        return joined.length() > MAX_PRODUCT_SUMMARY_LENGTH
                ? joined.substring(0, MAX_PRODUCT_SUMMARY_LENGTH)
                : joined;
    }

    private static String echoFieldOf(CertificationType certType) {
        switch (certType) {
            case ORGANIC: return "CertOrganicSn";
            case TAP: return "Tracecode";
            case CAS: return "Emblem_ID";
            default: throw new IllegalArgumentException("不支援的認證類型: " + certType.value());
        }
    }

    private static String expiryFieldOf(CertificationType certType) {
        switch (certType) {
            case ORGANIC: return "EffectiveDate";
            case TAP: return "ValidDate";
            default: return "__none__";
        }
    }

    private static String holderNameFieldOf(CertificationType certType) {
        switch (certType) {
            case ORGANIC: return "Name";
            case TAP: return "Producer";
            default: return "Factory_CName";
        }
    }

    private static String holderAddressFieldOf(CertificationType certType) {
        switch (certType) {
            case ORGANIC: return "Address";
            case TAP: return "Place";
            default: return "Factory_Address";
        }
    }

    private static String issuerNameFieldOf(CertificationType certType) {
        switch (certType) {
            case ORGANIC: return "CompanyName";
            case TAP: return "CertificationName";
            default: return null;
        }
    }

    private static List<String> productFieldsOf(CertificationType certType) {
        switch (certType) {
            case ORGANIC: return List.of("Products", "ContainCrops");
            case TAP: return List.of("ProductName");
            default: return List.of("Product_Name", "PType_Name");
        }
    }

    private void writeCache(String cacheKey, GovVerifyResult result) {
        long ttl = ttlSecondsFor(result.validity());
        if (ttl <= 0) {
            log.warn("cacheSkipUnknown", "查驗結論為 UNKNOWN，不寫快取: certType=" + result.certType());
            return;
        }
        try {
            redisTemplate.opsForValue().set(cacheKey, toCacheJson(result), ttl, TimeUnit.SECONDS);
        } catch (DataAccessException e) {
            log.warn("cacheWriteUnavailable", "Redis 失聯，認證查驗結果快取寫回略過: " + e.getMessage());
        } catch (Exception e) {
            log.warn("cacheWriteFail", "認證查驗結果快取寫回失敗: " + e.getClass().getSimpleName());
        }
    }

    long ttlSecondsFor(Validity validity) {
        switch (validity) {
            case VALID:
                return govApiProperties.getCacheTtlExists();
            case NOT_FOUND:
                return govApiProperties.getCacheTtlNotExists();
            case EXPIRED:
            case TERMINATED:
            case SUSPENDED:
                return govApiProperties.getCacheTtlInvalid();
            default:
                return -1;
        }
    }

    String toCacheJson(GovVerifyResult r) {
        ObjectNode n = objectMapper.createObjectNode();
        n.put("certType", r.certType());
        n.put("certNo", r.certNo());
        n.put("queriedAt", r.queriedAt());
        n.put("found", r.found());
        n.put("validity", r.validity() == null ? Validity.UNKNOWN.name() : r.validity().name());
        n.put("statusRaw", r.statusRaw());
        n.put("expiresOn", r.expiresOn());
        n.put("holderName", r.holderName());
        n.put("holderAddress", r.holderAddress());
        n.put("issuerName", r.issuerName());
        n.put("productSummary", r.productSummary());
        n.put("matchedCount", r.matchedCount());
        n.set("rawExcerpt", r.rawExcerpt() == null ? objectMapper.createArrayNode() : r.rawExcerpt());
        return n.toString();
    }

    GovVerifyResult fromCacheJson(String json) {
        try {
            JsonNode n = objectMapper.readTree(json);
            if (n == null || !n.isObject()) {
                return null;
            }
            Validity validity = Validity.valueOf(n.path("validity").asText(Validity.UNKNOWN.name()));
            return new GovVerifyResult(
                    text(n, "certType"),
                    text(n, "certNo"),
                    text(n, "queriedAt"),
                    n.path("found").asBoolean(false),
                    validity,
                    text(n, "statusRaw"),
                    text(n, "expiresOn"),
                    text(n, "holderName"),
                    text(n, "holderAddress"),
                    text(n, "issuerName"),
                    text(n, "productSummary"),
                    n.path("matchedCount").asInt(0),
                    n.has("rawExcerpt") ? n.get("rawExcerpt") : objectMapper.createArrayNode());
        } catch (Exception e) {
            log.warn("cacheDecodeFail", "認證查驗快取內容無法判讀，視為未命中: " + e.getClass().getSimpleName());
            return null;
        }
    }

    private static String text(JsonNode node, String field) {
        if (node == null || field == null) {
            return null;
        }
        JsonNode v = node.get(field);
        if (v == null || v.isNull()) {
            return null;
        }
        String s = v.asText("").trim();
        return s.isEmpty() ? null : s;
    }

    private static LocalDate parseGovDate(String raw) {
        if (raw == null || raw.isBlank()) {
            return null;
        }
        String s = raw.trim();
        try {
            return LocalDate.parse(s, GOV_DATE);
        } catch (Exception ignored) {
        }
        try {
            return LocalDate.parse(s);
        } catch (Exception ignored) {
            return null;
        }
    }

    private static String normalizeDate(String raw) {
        LocalDate d = parseGovDate(raw);
        return d == null ? raw : d.toString();
    }

    private static String nowIso() {
        return Instant.now().truncatedTo(ChronoUnit.SECONDS).toString();
    }

    private String buildGovApiUrl(CertificationType certType, String certNo) {
        String baseUrl;

        switch (certType) {
            case ORGANIC:
                baseUrl = govApiProperties.getOrganicUrl();
                break;
            case TAP:
                baseUrl = govApiProperties.getTapUrl();
                break;
            case CAS:
                baseUrl = govApiProperties.getCasUrl();
                break;
            default:
                throw new IllegalArgumentException("不支援的認證類型: " + certType.value());
        }
        String paramName = echoFieldOf(certType);

        StringBuilder sb = new StringBuilder(baseUrl);
        sb.append("?").append(paramName).append("=").append(certNo);
        sb.append("&$top=1");

        String apiKey = govApiProperties.getApiKey1();
        if (apiKey != null && !apiKey.isEmpty()) {
            sb.append("&api_key=").append(apiKey);
        }

        return sb.toString();
    }

    private String buildCacheKey(CertificationType certType, String certNo) {
        return CACHE_PREFIX + certType.value() + ":" + sha256Short(certNo);
    }

    private String sha256Short(String input) {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            byte[] hash = digest.digest(input.getBytes(StandardCharsets.UTF_8));
            StringBuilder hex = new StringBuilder();
            for (byte b : hash) {
                hex.append(String.format("%02x", b));
            }
            return hex.substring(0, 16);
        } catch (Exception e) {
            throw new IllegalStateException("SHA-256 not supported by JVM", e);
        }
    }

    public static class GovApiUnavailableException extends RuntimeException {
        public GovApiUnavailableException(String message) {
            super(message);
        }
    }

    public static class GovApiResponseException extends RuntimeException {
        public GovApiResponseException(String message) {
            super(message);
        }
    }
}
