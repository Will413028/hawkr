package io.github.will413028.hawkr.order.checkout;

import io.github.will413028.hawkr.common.utils.code.GrpcResponseCode;
import io.github.will413028.hawkr.common.utils.code.InvoiceCarrierSelectionMode;
import io.github.will413028.hawkr.common.utils.code.InvoiceDocumentKind;
import io.github.will413028.hawkr.order.exception.OrderBusinessException;
import io.github.will413028.hawkr.order.grpc.CheckoutInvoiceRequest;

import java.util.regex.Pattern;

public final class InvoiceIntakeResolver {
    private static final Pattern TAX_ID = Pattern.compile("^[0-9]{8}$");

    private static final Pattern DONATION_CODE = Pattern.compile("^[0-9]{3,7}$");

    private static final Pattern NOTIFY_EMAIL =
            Pattern.compile("^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$");

    static final int BUYER_TITLE_MAX = 60;

    static final int NOTIFY_EMAIL_MAX = 254;

    private InvoiceIntakeResolver() {
    }

    public record Snapshot(
            String invoiceKind,
            String carrierSelectionMode,
            Long buyerInvoicePreferenceId,
            String buyerTaxId,
            String buyerTitle,
            String donationCode,
            String notifyEmail
    ) {
    }

    public static Snapshot defaultSnapshot() {
        return new Snapshot(
                InvoiceDocumentKind.B2C.value(),
                InvoiceCarrierSelectionMode.USE_BUYER_DEFAULT.value(),
                null, null, null, null, null);
    }

    public static Snapshot resolve(CheckoutInvoiceRequest request, boolean hasInvoice) {
        if (!hasInvoice || request == null) {
            return defaultSnapshot();
        }

        String profileId = trimToNull(request.getProfileId());
        String buyerTaxId = trimToNull(request.getBuyerTaxId());
        String buyerTitle = trimToNull(request.getBuyerTitle());
        String donationCode = trimToNull(request.getDonationCode());
        String notifyEmail = trimToNull(request.getNotifyEmail());

        if ("0".equals(profileId)) {
            profileId = null;
        }

        int targets = (profileId != null ? 1 : 0)
                + (buyerTaxId != null ? 1 : 0)
                + (donationCode != null ? 1 : 0);
        if (targets > 1) {
            throw new OrderBusinessException(GrpcResponseCode.INVOICE_TARGET_CONFLICT);
        }

        Long preferenceId = null;
        if (profileId != null) {
            preferenceId = parsePositiveId(profileId);
        }
        if (buyerTaxId != null && !TAX_ID.matcher(buyerTaxId).matches()) {
            throw new OrderBusinessException(GrpcResponseCode.INVOICE_CARRIER_INVALID);
        }
        if (donationCode != null && !DONATION_CODE.matcher(donationCode).matches()) {
            throw new OrderBusinessException(GrpcResponseCode.INVOICE_CARRIER_INVALID);
        }
        if (buyerTaxId != null) {
            if (buyerTitle == null) {
                throw new OrderBusinessException(GrpcResponseCode.INVOICE_CARRIER_INVALID);
            }
            if (buyerTitle.codePointCount(0, buyerTitle.length()) > BUYER_TITLE_MAX) {
                throw new OrderBusinessException(GrpcResponseCode.INVOICE_CARRIER_INVALID);
            }
        } else if (buyerTitle != null) {
            throw new OrderBusinessException(GrpcResponseCode.INVOICE_CARRIER_INVALID);
        }
        if (notifyEmail != null
                && (notifyEmail.length() > NOTIFY_EMAIL_MAX || !NOTIFY_EMAIL.matcher(notifyEmail).matches())) {
            throw new OrderBusinessException(GrpcResponseCode.INVOICE_CARRIER_INVALID);
        }

        String kind = buyerTaxId != null
                ? InvoiceDocumentKind.B2B.value()
                : InvoiceDocumentKind.B2C.value();

        String mode;
        if (buyerTaxId != null) {
            mode = InvoiceCarrierSelectionMode.NONE.value();
        } else if (donationCode != null) {
            mode = InvoiceCarrierSelectionMode.DONATION.value();
        } else if (preferenceId != null) {
            mode = InvoiceCarrierSelectionMode.EXPLICIT_PREFERENCE.value();
        } else {
            mode = InvoiceCarrierSelectionMode.USE_BUYER_DEFAULT.value();
        }

        return new Snapshot(kind, mode, preferenceId, buyerTaxId, buyerTitle, donationCode, notifyEmail);
    }

    private static Long parsePositiveId(String raw) {
        try {
            long v = Long.parseLong(raw);
            if (v <= 0) {
                throw new OrderBusinessException(GrpcResponseCode.INVOICE_CARRIER_INVALID);
            }
            return v;
        } catch (NumberFormatException e) {
            throw new OrderBusinessException(GrpcResponseCode.INVOICE_CARRIER_INVALID);
        }
    }

    private static String trimToNull(String v) {
        if (v == null) {
            return null;
        }
        String t = v.trim();
        return t.isEmpty() ? null : t;
    }
}
