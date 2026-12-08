import type {
	InvoiceLine,
	ManualIssuanceRequest,
} from "@/features/invoices/types";
import {
	INVOICE_CARRIER_TYPE_LABEL,
	INVOICE_LINE_TYPE_LABEL,
	INVOICE_TAX_CATEGORY_LABEL,
	InvoiceCarrierType,
	InvoiceDocumentKind,
	InvoiceIssuerType,
	InvoiceLineType,
	InvoiceRecipientType,
	InvoiceTaxCategory,
} from "@/lib/codemeta";

export const SOURCE_KIND_ORDER_SNAPSHOT = "ORDER_SNAPSHOT";
export const SOURCE_KIND_MANUAL_LINES = "MANUAL_LINES";

export const SOURCE_KIND_LABEL: Record<string, string> = {
	[SOURCE_KIND_ORDER_SNAPSHOT]: "沿用訂單快照",
	[SOURCE_KIND_MANUAL_LINES]: "手動輸入品項",
};

export const MAX_LINES = 50;

export const MAX_REASON_RUNES = 500;

export const ALLOWED_COMBOS: ReadonlyArray<{
	issuer: string;
	recipient: string;
	source: string;
	purpose: string;
}> = [
	{
		issuer: InvoiceIssuerType.SELLER,
		recipient: InvoiceRecipientType.BUYER,
		source: SOURCE_KIND_ORDER_SNAPSHOT,
		purpose: "補開一筆漏開的訂單發票",
	},
	{
		issuer: InvoiceIssuerType.SELLER,
		recipient: InvoiceRecipientType.EXTERNAL,
		source: SOURCE_KIND_MANUAL_LINES,
		purpose: "賣家對非會員買家開票（線下交易）",
	},
	{
		issuer: InvoiceIssuerType.PLATFORM,
		recipient: InvoiceRecipientType.SELLER,
		source: SOURCE_KIND_MANUAL_LINES,
		purpose: "平台服務費",
	},
	{
		issuer: InvoiceIssuerType.PLATFORM,
		recipient: InvoiceRecipientType.EXTERNAL,
		source: SOURCE_KIND_MANUAL_LINES,
		purpose: "平台對外部對象開票",
	},
];

export function isAllowedCombo(
	issuer: string,
	recipient: string,
	source: string,
): boolean {
	return ALLOWED_COMBOS.some(
		(c) =>
			c.issuer === issuer && c.recipient === recipient && c.source === source,
	);
}

export function allowedRecipients(issuer: string): string[] {
	return [
		...new Set(
			ALLOWED_COMBOS.filter((c) => c.issuer === issuer).map((c) => c.recipient),
		),
	];
}

export function allowedSources(issuer: string, recipient: string): string[] {
	return [
		...new Set(
			ALLOWED_COMBOS.filter(
				(c) => c.issuer === issuer && c.recipient === recipient,
			).map((c) => c.source),
		),
	];
}

export const TAX_CATEGORY_OPTIONS: ReadonlyArray<[string, string]> = (
	Object.keys(InvoiceTaxCategory) as Array<keyof typeof InvoiceTaxCategory>
).map((code) => [
	code,
	INVOICE_TAX_CATEGORY_LABEL[InvoiceTaxCategory[code]] ?? code,
]);

export const LINE_TYPE_OPTIONS: ReadonlyArray<[string, string]> = Object.values(
	InvoiceLineType,
).map((value) => [value, INVOICE_LINE_TYPE_LABEL[value] ?? value]);

export const A11_CARRIER_TYPES: ReadonlyArray<[string, string]> = [
	InvoiceCarrierType.MOBILE_BARCODE,
	InvoiceCarrierType.CITIZEN_CERT,
	InvoiceCarrierType.DONATION,
].map((value) => [value, INVOICE_CARRIER_TYPE_LABEL[value] ?? value]);

export function createInvoiceIdempotencyKey(): string {
	const uuid =
		typeof crypto !== "undefined" && typeof crypto.randomUUID === "function"
			? crypto.randomUUID()
			: `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 12)}`;
	return `inv-manual-${uuid}`;
}

export interface LineDraft {
	key: string;
	lineType: string;
	name: string;
	quantity: string;
	unitPrice: string;
	taxCategory: string;
}

export function parseStrictInt(raw: string): number | null {
	if (!/^-?\d{1,15}$/.test(raw)) return null;
	const n = Number(raw);
	return Number.isSafeInteger(n) ? n : null;
}

export function lineNetAmount(line: LineDraft): number | null {
	const qty = parseStrictInt(line.quantity);
	const unit = parseStrictInt(line.unitPrice);
	if (qty === null || unit === null) return null;
	return qty * unit;
}

export interface LineTotals {
	product: number;
	shipping: number;
	discount: number;
	total: number;

	incomplete: boolean;
}

export function summariseLines(lines: LineDraft[]): LineTotals {
	const totals: LineTotals = {
		product: 0,
		shipping: 0,
		discount: 0,
		total: 0,
		incomplete: false,
	};
	for (const line of lines) {
		const net = lineNetAmount(line);
		if (net === null) {
			totals.incomplete = true;
			continue;
		}
		if (line.lineType === InvoiceLineType.PRODUCT) totals.product += net;
		else if (line.lineType === InvoiceLineType.SHIPPING) totals.shipping += net;
		else if (line.lineType === InvoiceLineType.DISCOUNT) totals.discount += net;
		totals.total += net;
	}
	return totals;
}

export interface IssuanceDraft {
	issuerKind: string;
	issuerStoreId: string;
	recipientKind: string;
	recipientBuyerId: string;
	recipientStoreId: string;
	recipientName: string;
	recipientTaxId: string;
	recipientEmail: string;
	carrierType: string;
	carrierValue: string;
	sourceKind: string;
	orderNo: string;
	lines: LineDraft[];
	documentKind: string;
	reason: string;
}

export function issuanceBlockers(draft: IssuanceDraft): string[] {
	const out: string[] = [];

	if (
		!isAllowedCombo(draft.issuerKind, draft.recipientKind, draft.sourceKind)
	) {
		out.push("目前的「開票人 × 受票人 × 品項來源」不是合法組合。");
	}
	if (
		draft.issuerKind === InvoiceIssuerType.SELLER &&
		draft.issuerStoreId.trim() === ""
	) {
		out.push("開票人是賣家時必須填 store_id。");
	}
	if (
		draft.recipientKind === InvoiceRecipientType.BUYER &&
		draft.recipientBuyerId.trim() === ""
	) {
		out.push("受票人是買家時必須填 buyer_id。");
	}
	if (
		draft.recipientKind === InvoiceRecipientType.SELLER &&
		draft.recipientStoreId.trim() === ""
	) {
		out.push("受票人是賣家時必須填 store_id。");
	}
	if (
		draft.recipientKind === InvoiceRecipientType.EXTERNAL &&
		draft.recipientName.trim() === ""
	) {
		out.push("受票人是非平台會員時必須填抬頭。");
	}

	const hasTaxId = draft.recipientTaxId.trim() !== "";
	const hasCarrier = draft.carrierType !== "";
	if (hasTaxId && hasCarrier) {
		out.push("統一編號與載具（含捐贈碼）三者互斥，只能擇一。");
	}
	if (hasCarrier && draft.carrierValue.trim() === "") {
		out.push("選了載具就必須填載具內容。");
	}
	if (
		draft.documentKind === InvoiceDocumentKind.B2B &&
		!/^\d{8}$/.test(draft.recipientTaxId.trim())
	) {
		out.push("三聯式（B2B）的受票人統一編號必須是 8 位數字。");
	}
	if (draft.documentKind !== InvoiceDocumentKind.B2B && hasTaxId) {
		out.push("二聯式與收據不得帶受票人統一編號。");
	}

	if (
		draft.sourceKind === SOURCE_KIND_ORDER_SNAPSHOT &&
		draft.orderNo.trim() === ""
	) {
		out.push("沿用訂單快照時必須填訂單編號。");
	}
	if (draft.sourceKind === SOURCE_KIND_MANUAL_LINES) {
		if (draft.lines.length === 0) out.push("請至少新增一行品項。");
		if (draft.lines.length > MAX_LINES) out.push(`品項最多 ${MAX_LINES} 行。`);
		draft.lines.forEach((line, i) => {
			const seq = i + 1;
			if (line.name.trim() === "") out.push(`第 ${seq} 列缺品名。`);
			const qty = parseStrictInt(line.quantity);
			if (qty === null || qty <= 0)
				out.push(`第 ${seq} 列的數量必須是正整數。`);
			const unit = parseStrictInt(line.unitPrice);
			if (unit === null) out.push(`第 ${seq} 列的單價必須是整數。`);
			const net = lineNetAmount(line);
			if (net !== null) {
				if (line.lineType === InvoiceLineType.DISCOUNT && net >= 0) {
					out.push(`第 ${seq} 列是折抵，金額必須是負數。`);
				}
				if (line.lineType !== InvoiceLineType.DISCOUNT && net < 0) {
					out.push(`第 ${seq} 列不是折抵，金額不得為負數。`);
				}
			}
		});
		const totals = summariseLines(draft.lines);
		if (!totals.incomplete && totals.total <= 0) {
			out.push("合計金額必須大於 0。");
		}
	}

	const reason = draft.reason.trim();
	if (reason === "") out.push("請填寫開立理由。");
	if ([...reason].length > MAX_REASON_RUNES) {
		out.push(`理由最多 ${MAX_REASON_RUNES} 字。`);
	}
	return out;
}

export function hasMixedTaxCategories(draft: IssuanceDraft): boolean {
	if (draft.documentKind !== InvoiceDocumentKind.B2B) return false;
	if (draft.sourceKind !== SOURCE_KIND_MANUAL_LINES) return false;
	return new Set(draft.lines.map((l) => l.taxCategory)).size > 1;
}

export function toIssuanceRequest(draft: IssuanceDraft): ManualIssuanceRequest {
	const lines: InvoiceLine[] =
		draft.sourceKind === SOURCE_KIND_MANUAL_LINES
			? draft.lines.map((line) => ({
					lineType: line.lineType,
					name: line.name.trim(),
					quantity: line.quantity.trim(),
					unitPrice: line.unitPrice.trim(),
					netAmount: String(lineNetAmount(line) ?? 0),
					taxCategory: line.taxCategory,
				}))
			: [];
	return {
		issuer: {
			kind: draft.issuerKind,
			storeId:
				draft.issuerKind === InvoiceIssuerType.SELLER
					? draft.issuerStoreId.trim()
					: "",
		},
		recipient: {
			kind: draft.recipientKind,
			buyerId:
				draft.recipientKind === InvoiceRecipientType.BUYER
					? draft.recipientBuyerId.trim()
					: "",
			storeId:
				draft.recipientKind === InvoiceRecipientType.SELLER
					? draft.recipientStoreId.trim()
					: "",
			name: draft.recipientName.trim(),
			taxId: draft.recipientTaxId.trim(),
			email: draft.recipientEmail.trim(),
			carrierType: draft.carrierType,
			carrierValue: draft.carrierValue.trim(),
		},
		source: {
			kind: draft.sourceKind,
			orderNo:
				draft.sourceKind === SOURCE_KIND_ORDER_SNAPSHOT
					? draft.orderNo.trim()
					: "",
			lines,
		},
		documentKind: draft.documentKind,
		reason: draft.reason.trim(),
		confirmed: true,
	};
}
