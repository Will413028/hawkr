package io.github.will413028.hawkr.common.utils.code.helper;

import io.github.will413028.hawkr.common.utils.code.AccountType;

public final class AccountTypeRules {
    private AccountTypeRules() {
    }

    public static boolean covers(AccountType actual, AccountType required) {
        if (actual == required) {
            return true;
        }
        if (actual == AccountType.SELLER_AND_BUYER) {
            return required == AccountType.BUYER || required == AccountType.SELLER;
        }
        return false;
    }

    public static AccountType parse(String raw) {
        if (raw == null || raw.isBlank()) {
            throw new IllegalArgumentException("account-type 不可為空");
        }
        String trimmed = raw.trim();

        if (AccountType.isValidValue(trimmed)) {
            return AccountType.fromValue(trimmed);
        }
        if (AccountType.isValidCode(trimmed)) {
            return AccountType.fromCode(trimmed);
        }
        String lower = trimmed.toLowerCase();
        for (AccountType type : AccountType.values()) {
            if (type.code().toLowerCase().equals(lower)) {
                return type;
            }
        }
        throw new IllegalArgumentException("無法識別的 account-type: " + raw);
    }
}
