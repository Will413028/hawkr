package io.github.will413028.hawkr.payuni.http;

import java.util.Map;

public record PayUniApiResponse(
        String status,
        String message,
        Map<String, String> decryptedData
) {
    private static final String FIELD_TRADE_STATUS    = "TradeStatus";
    private static final String FIELD_TRADE_NO        = "TradeNo";
    private static final String FIELD_MER_TRADE_NO    = "MerTradeNo";
    private static final String FIELD_TRADE_AMT       = "TradeAmt";
    private static final String FIELD_BANK_TYPE       = "BankType";
    private static final String FIELD_PAY_NO          = "PayNo";
    private static final String FIELD_EXPIRE_DATE     = "ExpireDate";
    private static final String FIELD_CLOSE_STATUS    = "CloseStatus";
    private static final String FIELD_MESSAGE         = "Message";

    public boolean isSuccess() {
        return "SUCCESS".equalsIgnoreCase(status);
    }

    public String getData(String key) {
        return decryptedData != null ? decryptedData.get(key) : null;
    }

    public String getMerTradeNo() {
        return getDualFormat(FIELD_MER_TRADE_NO);
    }

    public String getProviderTradeNo() {
        return getDualFormat(FIELD_TRADE_NO);
    }

    public String getTradeStatus() {
        return getDualFormat(FIELD_TRADE_STATUS);
    }

    public Long getTradeAmount() {
        String amt = getDualFormat(FIELD_TRADE_AMT);
        if (amt == null || amt.isEmpty()) return null;
        try {
            return Long.parseLong(amt);
        } catch (NumberFormatException e) {
            return null;
        }
    }

    public String getAtmBankCode() {
        return getDualFormat(FIELD_BANK_TYPE);
    }

    public String getAtmVirtualAccount() {
        return getDualFormat(FIELD_PAY_NO);
    }

    public String getAtmExpireDate() {
        return getDualFormat(FIELD_EXPIRE_DATE);
    }

    public String getCloseStatus() {
        return getDualFormat(FIELD_CLOSE_STATUS);
    }

    public String getErrorMessage() {
        if (decryptedData != null) {
            String msg = decryptedData.get(FIELD_MESSAGE);
            if (msg != null && !msg.isEmpty()) {
                return msg;
            }
        }
        return message;
    }

    private String getDualFormat(String field) {
        if (decryptedData == null) return null;
        String v = decryptedData.get("Result[0][" + field + "]");
        if (v == null || v.isEmpty()) {
            v = decryptedData.get(field);
        }
        return (v == null || v.isEmpty()) ? null : v;
    }

    public int getGrantQueryResultCount() {
        if (decryptedData == null) return 0;
        int i = 0;
        while (decryptedData.containsKey("Result[" + i + "][TradeNo]")
                || decryptedData.containsKey("Result[" + i + "][Type]")) {
            i++;
        }
        return i;
    }

    public String getGrantQueryTradeNo(int index) {
        return grantQueryField(index, "TradeNo");
    }

    public String getGrantQueryType(int index) {
        return grantQueryField(index, "Type");
    }

    public String getGrantQueryFundsAmt(int index) {
        return grantQueryField(index, "FundsAmt");
    }

    public String getGrantQueryExecuteAmt(int index) {
        return grantQueryField(index, "ExecuteAmt");
    }

    private String grantQueryField(int index, String field) {
        if (decryptedData == null) return null;
        String v = decryptedData.get("Result[" + index + "][" + field + "]");
        return (v == null || v.isEmpty()) ? null : v;
    }

    public int getGrantQueryPageTotal() {
        if (decryptedData == null) return 1;
        String v = decryptedData.get("PageInfo[Total]");
        if (v == null || v.isBlank()) return 1;
        try {
            int total = Integer.parseInt(v.trim());
            return total > 0 ? total : 1;
        } catch (NumberFormatException e) {
            return 1;
        }
    }
}
