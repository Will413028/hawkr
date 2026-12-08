package io.github.will413028.hawkr.product.service;

import ch.qos.logback.classic.Logger;
import ch.qos.logback.classic.spi.ILoggingEvent;
import ch.qos.logback.classic.spi.IThrowableProxy;
import ch.qos.logback.core.read.ListAppender;
import io.github.will413028.hawkr.common.utils.code.CertificationType;
import io.github.will413028.hawkr.product.config.GovApiProperties;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.extension.ExtendWith;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import org.mockito.Mock;
import org.mockito.junit.jupiter.MockitoExtension;
import org.mockito.junit.jupiter.MockitoSettings;
import org.mockito.quality.Strictness;
import org.slf4j.LoggerFactory;
import org.springframework.data.redis.core.StringRedisTemplate;
import org.springframework.data.redis.core.ValueOperations;
import org.springframework.test.util.ReflectionTestUtils;

import java.net.http.HttpClient;
import java.net.http.HttpResponse;

import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.anyLong;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.Mockito.doReturn;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

@ExtendWith(MockitoExtension.class)
@MockitoSettings(strictness = Strictness.LENIENT)
@DisplayName("GovCertificationService: cert_no 白名單與例外不外洩 api_key")
class GovCertificationServiceTest {
    private static final String API_KEY = "TESTAPIKEYFAKEVALUE7Q4W8E2R6T0Y5";

    @Mock
    private StringRedisTemplate redisTemplate;

    @Mock
    private ValueOperations<String, String> valueOps;

    @Mock
    private HttpClient httpClient;

    private GovApiProperties props;
    private GovCertificationService service;
    private Logger logbackLogger;
    private ListAppender<ILoggingEvent> appender;

    @BeforeEach
    void setUp() {
        props = new GovApiProperties();
        props.setApiKey1(API_KEY);

        when(redisTemplate.opsForValue()).thenReturn(valueOps);
        when(valueOps.get(anyString())).thenReturn(null);

        service = new GovCertificationService(props, redisTemplate);
        ReflectionTestUtils.setField(service, "httpClient", httpClient);

        logbackLogger = (Logger) LoggerFactory.getLogger(GovCertificationService.class);
        appender = new ListAppender<>();
        appender.start();
        logbackLogger.addAppender(appender);
    }

    @AfterEach
    void tearDown() {
        logbackLogger.detachAppender(appender);
        appender.stop();
    }

    private String capturedLogText() {
        StringBuilder sb = new StringBuilder();
        for (ILoggingEvent event : appender.list) {
            sb.append(event.getFormattedMessage()).append('\n');
            IThrowableProxy t = event.getThrowableProxy();
            while (t != null) {
                sb.append(t.getClassName()).append(": ").append(t.getMessage()).append('\n');
                t = t.getCause();
            }
        }
        return sb.toString();
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "1-008-131005",
            "1-009-300022",
            "TAP-2025-0032",
            "CAS-2025-1234",
            "ALI-TEA-2026-015",
            "abc_123",
            "A",
    })
    @DisplayName("合法 cert_no（英數 / 連字號 / 底線）一律放行")
    void acceptsWhitelistedCertNo(String certNo) {
        assertTrue(GovCertificationService.isValidCertNo(certNo), "應視為合法：" + certNo);
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "1-008 131005",
            "1-008-131005<x>",
            "abc{}",
            "abc|def",
            "abc^def",
            "%41",
            "abc&api_key=stolen",
            "abc?x=1",
            "abc#frag",
            "有機認證",
            "abc/def",
            "",
            "   ",
    })
    @DisplayName("含非白名單字元的 cert_no 一律拒絕")
    void rejectsNonWhitelistedCertNo(String certNo) {
        assertFalse(GovCertificationService.isValidCertNo(certNo), "應視為不合法：" + certNo);
    }

    @Test
    @DisplayName("null 與超過長度上限的 cert_no 也要拒絕")
    void rejectsNullAndOverlongCertNo() {
        assertFalse(GovCertificationService.isValidCertNo(null));
        assertTrue(GovCertificationService.isValidCertNo("A".repeat(GovCertificationService.CERT_NO_MAX_LENGTH)));
        assertFalse(GovCertificationService.isValidCertNo("A".repeat(GovCertificationService.CERT_NO_MAX_LENGTH + 1)));
    }

    @Test
    @DisplayName("非法 cert_no 在打政府 API 之前就被擋下，且不得誤觸 circuit breaker")
    void invalidCertNoRejectedBeforeCallingGovApi() throws Exception {
        assertThrows(IllegalArgumentException.class,
                () -> service.verify("1-008-131005<x>", CertificationType.ORGANIC));

        verify(httpClient, never()).send(any(), any());
        verify(valueOps, never()).set(anyString(), anyString(), anyLong(), any());
    }

    @Test
    @DisplayName("非法 cert_no 被拒時，例外訊息本身不得帶出 api_key")
    void rejectionMessageDoesNotLeakApiKey() {
        IllegalArgumentException ex = assertThrows(IllegalArgumentException.class,
                () -> service.verify("1-008 131005", CertificationType.ORGANIC));
        assertFalse(String.valueOf(ex.getMessage()).contains(API_KEY),
                "拒絕訊息外洩 api_key：" + ex.getMessage());
        assertFalse(capturedLogText().contains(API_KEY),
                "log 外洩 api_key：" + capturedLogText());
    }

    @Test
    @DisplayName("catch-all 分支：底層例外訊息含 api_key 時，不得把整個例外物件交給 logger")
    void catchAllMustNotLeakApiKey() throws Exception {
        String leakyMessage = "Illegal character in query at index 60: "
                + props.getOrganicUrl() + "?CertOrganicSn=bad&$top=1&api_key=" + API_KEY;
        when(httpClient.send(any(), any())).thenThrow(new IllegalArgumentException(leakyMessage));

        assertThrows(GovCertificationService.GovApiUnavailableException.class,
                () -> service.verify("1-008-131005", CertificationType.ORGANIC));

        String logged = capturedLogText();
        assertFalse(logged.contains(API_KEY), "catch-all 把含 api_key 的例外寫進 log：" + logged);
        assertTrue(logged.contains("IllegalArgumentException"),
                "仍需保留例外類別名稱供診斷，實際：" + logged);
    }

    @Test
    @DisplayName("catch-all 仍維持既有語意：轉成 GovApiUnavailableException 並觸發 circuit breaker")
    void catchAllStillOpensCircuitAndThrowsUnavailable() throws Exception {
        when(httpClient.send(any(), any())).thenThrow(new IllegalStateException("boom"));

        assertThrows(GovCertificationService.GovApiUnavailableException.class,
                () -> service.verify("1-008-131005", CertificationType.ORGANIC));

        verify(valueOps).set(anyString(), anyString(), anyLong(), any());
    }

    @Test
    @DisplayName("合法 cert_no 正常查到有效資料時仍回傳 true")
    @SuppressWarnings("unchecked")
    void validCertNoStillReachesGovApi() throws Exception {
        HttpResponse<String> response = mock(HttpResponse.class);
        when(response.statusCode()).thenReturn(200);
        when(response.body()).thenReturn("{\"RS\":\"OK\",\"Data\":[{\"CertOrganicSn\":\"1-008-131005\","
                + "\"Status\":\"通過\",\"EffectiveDate\":\"2099/12/31\"}],\"Next\":false}");
        doReturn(response).when(httpClient).send(any(), any());

        assertTrue(service.verify("1-008-131005", CertificationType.ORGANIC));
    }

    @Test
    @DisplayName("Status=結束（已失效）→ 不算 VERIFIED，即使查得到資料")
    @SuppressWarnings("unchecked")
    void terminatedCertIsNotVerified() throws Exception {
        HttpResponse<String> response = mock(HttpResponse.class);
        when(response.statusCode()).thenReturn(200);
        when(response.body()).thenReturn("{\"RS\":\"OK\",\"Data\":[{\"CertOrganicSn\":\"1-008-131005\","
                + "\"Status\":\"結束\",\"EffectiveDate\":\"2099/12/31\"}],\"Next\":false}");
        doReturn(response).when(httpClient).send(any(), any());

        assertFalse(service.verify("1-008-131005", CertificationType.ORGANIC));
    }
}
