package io.github.will413028.hawkr.common.grpc;

import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;

import java.util.List;

public final class DelegationContextValidator {
    private DelegationContextValidator() {}

    public static void validate(DelegationContext d, long storeId, String capability) {
        validate(d, storeId, capability, "");
    }

    public static void validate(DelegationContext d, long storeId, String capability,
                                String requestIdempotencyKey) {
        if (d == null) {
            return;
        }

        if (isBlank(d.getSessionId()) || isBlank(d.getOperatorAdminId()) || isBlank(d.getCapability())) {
            throw contractMismatch("代行語境缺少必要欄位");
        }

        if (DelegationCapability.requiresAuditLog(capability) && isBlank(d.getAuditLogId())) {
            throw contractMismatch("代行寫入必須帶稽核列 ID");
        }

        if (!DelegationCapability.ALL.contains(d.getCapability())) {
            throw contractMismatch("代行能力宣告與本 RPC 的契約不符");
        }

        if (!d.getCapability().equals(capability)) {
            throw contractMismatch("代行能力宣告與本 RPC 的契約不符");
        }

        if (storeId <= 0) {
            throw contractMismatch("代行請求缺少店家歸屬鍵");
        }

        if (!isBlank(requestIdempotencyKey) && !isBlank(d.getIdempotencyKey())
                && !requestIdempotencyKey.equals(d.getIdempotencyKey())) {
            throw contractMismatch("冪等鍵與代行語境不一致");
        }
    }

    public static void validateBatch(DelegationContext d, long storeId, String capability,
                                     String requestIdempotencyKey, List<String> itemAuditLogIds) {
        if (d == null) {
            return;
        }
        if (itemAuditLogIds == null || itemAuditLogIds.isEmpty()) {
            throw contractMismatch("代行批次必須至少一項");
        }
        for (String auditLogId : itemAuditLogIds) {
            if (isBlank(auditLogId)) {
                throw contractMismatch("代行批次每一項都必須帶稽核列 ID");
            }
        }
        validateWithoutAuditLog(d, storeId, capability, requestIdempotencyKey);
    }

    private static void validateWithoutAuditLog(DelegationContext d, long storeId, String capability,
                                                String requestIdempotencyKey) {
        if (isBlank(d.getSessionId()) || isBlank(d.getOperatorAdminId()) || isBlank(d.getCapability())) {
            throw contractMismatch("代行語境缺少必要欄位");
        }
        if (!DelegationCapability.ALL.contains(d.getCapability())
                || !d.getCapability().equals(capability)) {
            throw contractMismatch("代行能力宣告與本 RPC 的契約不符");
        }
        if (storeId <= 0) {
            throw contractMismatch("代行請求缺少店家歸屬鍵");
        }
        if (!isBlank(requestIdempotencyKey) && !isBlank(d.getIdempotencyKey())
                && !requestIdempotencyKey.equals(d.getIdempotencyKey())) {
            throw contractMismatch("冪等鍵與代行語境不一致");
        }
    }

    public static void requireResourceOwned(long resourceStoreId, long ownerStoreId) {
        if (resourceStoreId != ownerStoreId) {
            throw new DelegationDeniedException(GrpcResponseCode.DELEGATION_RESOURCE_NOT_OWNED);
        }
    }

    private static DelegationDeniedException contractMismatch(String message) {
        return new DelegationDeniedException(GrpcResponseCode.DELEGATION_INTERNAL_CONTRACT_MISMATCH, message);
    }

    private static boolean isBlank(String s) {
        return s == null || s.isEmpty();
    }
}
