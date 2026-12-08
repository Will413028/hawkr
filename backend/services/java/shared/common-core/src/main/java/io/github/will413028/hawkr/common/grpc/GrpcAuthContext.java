package io.github.will413028.hawkr.common.grpc;

import io.github.will413028.hawkr.common.utils.code.AccountType;
import io.github.will413028.hawkr.common.utils.code.helper.AccountTypeRules;
import io.grpc.Context;
import io.grpc.Status;
import io.grpc.StatusRuntimeException;

import java.util.Arrays;
import java.util.stream.Collectors;

public final class GrpcAuthContext {
    public static final String HEADER_ACCOUNT_ID = "x-account-id";

    public static final String HEADER_ACCOUNT_TYPE = "x-account-type";

    public static final String HEADER_INTERNAL_SERVICE = "x-internal-service";

    public static final String HEADER_INTERNAL_TS = "x-internal-ts";

    public static final String HEADER_INTERNAL_NONCE = "x-internal-nonce";

    public static final String HEADER_INTERNAL_SIG = "x-internal-sig";

    public static final Context.Key<Long> ACCOUNT_ID = Context.key("grpc-auth-account-id");

    public static final Context.Key<String> ACCOUNT_TYPE = Context.key("grpc-auth-account-type");

    public static final Context.Key<Boolean> INTERNAL_CALL = Context.key("grpc-auth-internal-call");

    private static volatile boolean skipAccountTypeCheck = false;

    private GrpcAuthContext() {}

    public static void setSkipAccountTypeCheck(boolean skip) {
        skipAccountTypeCheck = skip;
    }

    public static boolean isInternalCall() {
        return Boolean.TRUE.equals(INTERNAL_CALL.get());
    }

    public static Long getAccountId() {
        return ACCOUNT_ID.get();
    }

    public static AccountType getAccountType() {
        String raw = ACCOUNT_TYPE.get();
        if (raw == null || raw.isBlank()) {
            return null;
        }
        try {
            return AccountTypeRules.parse(raw.trim());
        } catch (IllegalArgumentException e) {
            return null;
        }
    }

    public static boolean hasAccountType(AccountType type) {
        AccountType current = getAccountType();
        if (current == null) {
            return false;
        }
        return AccountTypeRules.covers(current, type);
    }

    public static long requireAccountId() {
        Long accountId = getAccountId();

        if (isInternalCall()) {
            return accountId != null && accountId > 0 ? accountId : 0L;
        }

        if (accountId == null || accountId <= 0) {
            throw Status.UNAUTHENTICATED
                    .withDescription("請先登入")
                    .asRuntimeException();
        }
        return accountId;
    }

    public static void requireAccountType(AccountType... allowed) {
        if (isInternalCall()) {
            return;
        }

        if (skipAccountTypeCheck) {
            requireAccountId();
            return;
        }

        AccountType currentType = getAccountType();
        if (currentType == null) {
            throw Status.UNAUTHENTICATED
                    .withDescription("請先登入")
                    .asRuntimeException();
        }
        for (AccountType required : allowed) {
            if (AccountTypeRules.covers(currentType, required)) {
                return;
            }
        }
        String allowedStr = Arrays.stream(allowed)
                .map(a -> a.value() + "(" + a.code() + ")")
                .collect(Collectors.joining(", "));
        throw Status.PERMISSION_DENIED
                .withDescription("無權操作：您的帳號類型無法執行此操作（需要: " + allowedStr + "）")
                .asRuntimeException();
    }

    public static void requireSellerOrDelegated(DelegationContext delegation, long storeId, String capability) {
        requireSellerOrDelegated(delegation, storeId, capability, "");
    }

    public static void requireSellerOrDelegated(DelegationContext delegation, long storeId, String capability,
                                                String requestIdempotencyKey) {
        if (delegation == null) {
            requireAccountType(AccountType.SELLER);
            return;
        }
        DelegationContextValidator.validate(delegation, storeId, capability, requestIdempotencyKey);
    }

    public static void requireOwnership(Long resourceOwnerId) {
        long callerId = requireAccountId();
        if (resourceOwnerId == null || !resourceOwnerId.equals(callerId)) {
            throw Status.PERMISSION_DENIED
                    .withDescription("無權操作此資源")
                    .asRuntimeException();
        }
    }
}
