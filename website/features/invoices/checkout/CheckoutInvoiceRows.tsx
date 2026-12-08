"use client";

import type { ReactNode } from "react";
import { InvoiceModeBadge } from "@/features/invoices/components/InvoiceModeBadge";
import { MaskedValue } from "@/features/invoices/components/MaskedValue";
import { INVOICE_CHECKOUT_TEXT } from "@/features/invoices/i18n";
import { useOrderInvoice } from "@/lib/hooks/useOrderInvoice";
import {
	checkoutInvoiceCarrier,
	checkoutPaidInvoiceNotice,
} from "@/lib/invoices/checkoutInvoiceNotice";

const T = INVOICE_CHECKOUT_TEXT;

const ROW_CLASS =
	"flex justify-between items-center gap-3 border-t border-divider pt-3";
const LABEL_CLASS = "text-sm font-medium text-foreground-muted";
const VALUE_CLASS = "text-sm font-bold text-foreground";

function Row({ label, children }: { label: string; children: ReactNode }) {
	return (
		<div className={ROW_CLASS}>
			<span className={LABEL_CLASS}>{label}</span>
			{children}
		</div>
	);
}

export function CheckoutInvoiceRows({ orderNo }: { orderNo: string }) {
	const { invoice, loading, notFound } = useOrderInvoice(orderNo);

	if (notFound) return null;

	if (!invoice) {
		if (loading) {
			return (
				<Row label={T.fieldState}>
					<span className={VALUE_CLASS}>{T.pendingValue}</span>
				</Row>
			);
		}
		return null;
	}

	const notice = checkoutPaidInvoiceNotice(invoice.invoiceMode);
	const carrier = checkoutInvoiceCarrier(invoice.documents);

	return (
		<>
			<Row label={T.fieldState}>
				<span
					className={`${VALUE_CLASS} flex flex-wrap items-center justify-end gap-2 min-w-0 text-right`}
				>
					<InvoiceModeBadge mode={invoice.invoiceMode} />
					{notice}
				</span>
			</Row>

			{carrier ? (
				<Row label={T.fieldCarrier}>
					<MaskedValue
						value={carrier}
						label={T.fieldCarrier}
						className={`${VALUE_CLASS} truncate min-w-0`}
					/>
				</Row>
			) : null}

			{invoice.notifiedEmailMasked ? (
				<Row label={T.fieldNotifiedEmail}>
					<MaskedValue
						value={invoice.notifiedEmailMasked}
						label={T.fieldNotifiedEmail}
						className={`${VALUE_CLASS} truncate min-w-0`}
					/>
				</Row>
			) : null}
		</>
	);
}

export default CheckoutInvoiceRows;
