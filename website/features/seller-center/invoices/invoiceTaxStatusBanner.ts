import { SellerTaxReviewStatus } from "@/lib/codemeta/enums";
import type { StatusBannerTone } from "@/lib/seller/status-tone";

export interface InvoiceTaxStatusBanner {
	tone: StatusBannerTone;
	title: string;
	description: string;

	showDeadline: boolean;

	editable: boolean;

	ctaLabel?: string;
	ctaHref?: string;

	unknown: boolean;
}

const TAX_STATUS_HREF = "/seller-center/invoices/tax-status";

const RECEIPT_AUTH_HINT =
	"若你屬於免用統一發票，現在就可以先完成收據代製授權，核定後立即生效。";

interface BannerInput {
	reviewStatus: string;

	selfIssueEffective?: boolean;

	cooldownUntilText?: string;

	withNavigationCta?: boolean;
}

export function invoiceTaxStatusBanner(
	input: BannerInput,
): InvoiceTaxStatusBanner {
	const base = bannerFor(input);
	const description = input.selfIssueEffective
		? `${base.description}審核期間由你自行開立與交付發票。`
		: base.description;
	if (!input.withNavigationCta || base.unknown) {
		return { ...base, description };
	}
	return {
		...base,
		description,
		ctaLabel: "查看稅務身分",
		ctaHref: TAX_STATUS_HREF,
	};
}

function bannerFor(
	input: BannerInput,
): Omit<InvoiceTaxStatusBanner, "ctaLabel" | "ctaHref"> {
	const cooldown = input.cooldownUntilText
		? `可於 ${input.cooldownUntilText} 後重新申請。`
		: "";

	switch (input.reviewStatus) {
		case SellerTaxReviewStatus.NOT_STARTED:
			return {
				tone: "neutral",
				title: "尚未開始稅務身分設定",
				description:
					"完成稅務身分設定後，平台才會依核定結果決定發票的開立方式。",
				showDeadline: false,
				editable: true,
				unknown: false,
			};
		case SellerTaxReviewStatus.DRAFT:
			return {
				tone: "neutral",
				title: "稅務身分資料尚未送出",
				description: "資料還在草稿狀態，送出審核後平台才會開始處理。",
				showDeadline: false,
				editable: true,
				unknown: false,
			};
		case SellerTaxReviewStatus.SUPPLEMENT_REQUIRED:
			return {
				tone: "warning",
				title: "稅務身分需要補件",
				description: `請依平台備註補齊資料後重新送出；審核期限不會重新計算。${RECEIPT_AUTH_HINT}`,
				showDeadline: true,
				editable: true,
				unknown: false,
			};
		case SellerTaxReviewStatus.REJECTED:
			return {
				tone: "danger",
				title: "稅務身分審核未通過",
				description: `請修正資料後重新申請。${cooldown}`,
				showDeadline: false,
				editable: true,
				unknown: false,
			};
		case SellerTaxReviewStatus.EXPIRED:
			return {
				tone: "danger",
				title: "審核期限已過",
				description: `審核期限已過，目前無法接受新訂單。請重新送出申請；完成審核後會自動恢復。${cooldown}`,
				showDeadline: false,
				editable: true,
				unknown: false,
			};
		case SellerTaxReviewStatus.SUBMITTED:
		case SellerTaxReviewStatus.UNDER_REVIEW:
			return {
				tone: "info",
				title: "稅務身分審核中",
				description: `平台審核期間資料無法修改，完成後會通知你。${RECEIPT_AUTH_HINT}`,
				showDeadline: true,
				editable: false,
				unknown: false,
			};
		case SellerTaxReviewStatus.SELF_ISSUE_PENDING:
			return {
				tone: "info",
				title: "已具結，等待平台審核",
				description: `審核完成前，這段期間的發票由你自行開立與交付。${RECEIPT_AUTH_HINT}`,
				showDeadline: true,
				editable: false,
				unknown: false,
			};
		case SellerTaxReviewStatus.APPROVED_INVOICE_REQUIRED:
			return {
				tone: "success",
				title: "已核定應開立統一發票",
				description: "完成 AMEGO 串接後，平台會自動為你開立發票。",
				showDeadline: false,
				editable: false,
				unknown: false,
			};
		case SellerTaxReviewStatus.APPROVED_INVOICE_EXEMPT:
			return {
				tone: "success",
				title: "已核定免用統一發票",
				description: "完成收據代製授權後，平台會依你的授權製作收據。",
				showDeadline: false,
				editable: false,
				unknown: false,
			};
		case SellerTaxReviewStatus.REVOKED:
			return {
				tone: "danger",
				title: "稅務身分已被撤銷",
				description: "請聯繫平台客服了解後續處理方式。",
				showDeadline: false,
				editable: false,
				unknown: false,
			};
		default:
			return {
				tone: "neutral",
				title: "狀態更新中",
				description: "這個稅務身分狀態尚未支援顯示，請稍後重新整理。",
				showDeadline: false,
				editable: false,
				unknown: true,
			};
	}
}
