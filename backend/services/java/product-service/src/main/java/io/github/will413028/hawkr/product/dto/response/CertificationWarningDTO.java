package io.github.will413028.hawkr.product.dto.response;

public record CertificationWarningDTO(String certificationType,
                                      String certificateNo,
                                      String reason,
                                      String message) {
    public static final String REASON_INVALID_TYPE = "INVALID_TYPE";

    public static final String REASON_INVALID_CERT_NO = "INVALID_CERT_NO";

    public static final String REASON_CONCURRENT_CONFLICT = "CONCURRENT_CONFLICT";

    public static CertificationWarningDTO invalidType(String type, String certNo) {
        return new CertificationWarningDTO(nullToEmpty(type), nullToEmpty(certNo),
                REASON_INVALID_TYPE, "認證類型格式不正確，這一筆未被採用");
    }

    public static CertificationWarningDTO invalidCertNo(String type, String certNo) {
        return new CertificationWarningDTO(nullToEmpty(type), nullToEmpty(certNo),
                REASON_INVALID_CERT_NO, "認證編號格式不正確，這一筆未被採用");
    }

    public static CertificationWarningDTO concurrentConflict(String type, String certNo) {
        return new CertificationWarningDTO(nullToEmpty(type), nullToEmpty(certNo),
                REASON_CONCURRENT_CONFLICT,
                "另一個視窗剛送出同類型的認證，這一筆未被採用，請重新儲存");
    }

    private static String nullToEmpty(String v) {
        return v == null ? "" : v;
    }
}
