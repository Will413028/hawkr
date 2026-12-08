export interface ReceiptAuthGateCopy {
	title: string;
	description: string;
	ctaLabel: string;
	ctaHref: string;
	unknown: boolean;
}

const TAX_STATUS_HREF = "/seller-center/invoices/tax-status";

export const RECEIPT_INELIGIBLE_REASON = {
	NOT_APPROVED: "NOT_APPROVED",
	APPROVAL_REVOKED: "APPROVAL_REVOKED",
	APPROVAL_EXPIRED: "APPROVAL_EXPIRED",
} as const;

export function receiptAuthGateCopy(reason: string): ReceiptAuthGateCopy {
	const cta = { ctaLabel: "前往稅務身分", ctaHref: TAX_STATUS_HREF };
	switch (reason) {
		case RECEIPT_INELIGIBLE_REASON.NOT_APPROVED:
			return {
				title: "目前還不能授權平台代製收據",
				description:
					"送出稅務身分審核之後就可以先簽這份授權，不必等核定結果。你目前尚未送出審核、審核未通過或已逾期，或已核定為應開立統一發票——請到「稅務身分」確認狀態與下一步。",
				...cta,
				unknown: false,
			};
		case RECEIPT_INELIGIBLE_REASON.APPROVAL_REVOKED:
			return {
				title: "免用統一發票資格已撤銷",
				description:
					"平台已撤銷這家商店的免用統一發票核定。既有的收據不受影響，但目前無法新增授權。",
				...cta,
				unknown: false,
			};
		case RECEIPT_INELIGIBLE_REASON.APPROVAL_EXPIRED:
			return {
				title: "免用統一發票核定已到期",
				description: "核定已超過有效期限，請重新提交核定證明以恢復。",
				...cta,
				unknown: false,
			};
		default:
			return {
				title: "目前無法使用收據代製授權",
				description: "資格狀態更新中，請稍後再試或洽平台客服。",
				...cta,
				unknown: true,
			};
	}
}

export function isRevokedOrExpired(reason: string): boolean {
	return (
		reason === RECEIPT_INELIGIBLE_REASON.APPROVAL_REVOKED ||
		reason === RECEIPT_INELIGIBLE_REASON.APPROVAL_EXPIRED
	);
}
