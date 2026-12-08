export const ORDER_INVOICE_STATE = {
	AWAITING_PAYMENT: "AWAITING_PAYMENT",

	ORDER_CANCELLED: "ORDER_CANCELLED",
	PROCESSING: "PROCESSING",
	SELLER_WILL_ISSUE: "SELLER_WILL_ISSUE",
	SELLER_SELF_ISSUED: "SELLER_SELF_ISSUED",
	ISSUED: "ISSUED",
	VOIDED: "VOIDED",
	ALLOWANCE_APPLIED: "ALLOWANCE_APPLIED",
	FAILED: "FAILED",
} as const;

export interface OrderInvoiceStateBanner {
	title: string;

	tone: "info" | "warning" | "danger";

	role: "status" | "alert";

	showRefresh: boolean;

	unknown: boolean;
}

const PROCESSING_BANNER: OrderInvoiceStateBanner = {
	title: "處理中",
	tone: "info",
	role: "status",
	showRefresh: true,
	unknown: false,
};

export function foldOrderInvoiceState(
	state: string,
): OrderInvoiceStateBanner | null {
	switch (state) {
		case ORDER_INVOICE_STATE.AWAITING_PAYMENT:
			return {
				title: "待付款",
				tone: "info",
				role: "status",
				showRefresh: false,
				unknown: false,
			};
		case ORDER_INVOICE_STATE.ORDER_CANCELLED:
			return {
				title: "訂單已取消",
				tone: "info",
				role: "status",
				showRefresh: false,
				unknown: false,
			};
		case ORDER_INVOICE_STATE.PROCESSING:
			return PROCESSING_BANNER;
		case ORDER_INVOICE_STATE.SELLER_WILL_ISSUE:
			return {
				title: "賣家自行開立",
				tone: "warning",
				role: "status",
				showRefresh: false,
				unknown: false,
			};
		case ORDER_INVOICE_STATE.SELLER_SELF_ISSUED:
			return {
				title: "賣家已自行開立發票",
				tone: "warning",
				role: "status",
				showRefresh: false,
				unknown: false,
			};
		case ORDER_INVOICE_STATE.ISSUED:
		case ORDER_INVOICE_STATE.VOIDED:
		case ORDER_INVOICE_STATE.ALLOWANCE_APPLIED:
			return null;
		case ORDER_INVOICE_STATE.FAILED:
			return {
				title: "發票開立異常",
				tone: "danger",
				role: "alert",
				showRefresh: false,
				unknown: false,
			};
		default:
			return { ...PROCESSING_BANNER, unknown: true };
	}
}

export function orderInvoiceEmptyHint(state: string): string {
	switch (state) {
		case ORDER_INVOICE_STATE.AWAITING_PAYMENT:
			return "付款完成後開始處理。";
		case ORDER_INVOICE_STATE.ORDER_CANCELLED:
			return "這筆訂單已取消，不會開立發票。";
		case ORDER_INVOICE_STATE.SELLER_WILL_ISSUE:
		case ORDER_INVOICE_STATE.SELLER_SELF_ISSUED:
			return "這筆訂單的發票由賣家自行開立；尚未收到時可從此處提出申訴。";
		case ORDER_INVOICE_STATE.FAILED:
			return "目前還沒有可查看的發票文件。";
		default:
			return "系統正在處理，完成後會寄送 Email。";
	}
}

export function invoiceFileUnavailableHint(reason: string): string {
	switch (reason) {
		case "CARRIER_NOT_WON":
			return "使用載具的發票在中獎後才會提供 PDF。";
		case "EXPIRED":
			return "這份文件已超過可查詢期限，若需要副本請提出申訴。";
		case "NOT_APPLICABLE":
			return "這類文件沒有可下載的 PDF。";
		default:
			return "目前沒有可下載的 PDF。";
	}
}
