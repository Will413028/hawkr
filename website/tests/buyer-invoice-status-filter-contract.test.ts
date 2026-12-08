import assert from "node:assert/strict";
import { test } from "node:test";
import { STATUS_FILTERS } from "@/features/invoices/screens/BuyerInvoiceListClient";
import {
	INVOICE_DOCUMENT_STATUS_LABEL,
	InvoiceDocumentStatus,
} from "@/lib/codemeta/enums";
import { foldInvoiceDocumentStatus } from "@/lib/invoices/documentStatus";

const ALL_STATUSES: readonly string[] = Object.values(InvoiceDocumentStatus);

const PILL_VALUES: readonly string[] = STATUS_FILTERS.map(
	(item) => item.value as string,
).filter((value) => value !== "");

function bucketsByFoldedLabel(): Map<string, string[]> {
	const buckets = new Map<string, string[]>();
	for (const status of ALL_STATUSES) {
		const { label } = foldInvoiceDocumentStatus(status);
		const bucket = buckets.get(label);
		if (bucket) bucket.push(status);
		else buckets.set(label, [status]);
	}
	return buckets;
}

function oneToOneStatuses(): Set<string> {
	const out = new Set<string>();
	for (const members of bucketsByFoldedLabel().values()) {
		if (members.length === 1) out.add(members[0]);
	}
	return out;
}

test("B09 推導前提成立（值域、pill、1:1 集合都不是空的）", () => {
	assert.ok(
		ALL_STATUSES.length > 0,
		"CodeMeta 的 InvoiceDocumentStatus 值域是空的——推導失去意義",
	);
	assert.ok(
		PILL_VALUES.length > 0,
		"STATUS_FILTERS 沒有任何非空 pill——底下的 ⊆ 斷言會恆真",
	);
	assert.ok(
		oneToOneStatuses().size > 0,
		"推導出的 1:1 集合是空的——fold 把所有狀態都折在一起了？",
	);
});

test("B09 每顆狀態 pill 都是買家投影 1:1 的原值（折疊值不得開 pill）", () => {
	const buckets = bucketsByFoldedLabel();
	const oneToOne = oneToOneStatuses();

	for (const value of PILL_VALUES) {
		assert.ok(
			ALL_STATUSES.includes(value),
			`pill「${value}」不在 CodeMeta 的 InvoiceDocumentStatus 值域裡——` +
				"它送給端點 68 之後永遠篩不到任何東西",
		);

		const { label } = foldInvoiceDocumentStatus(value);
		const sameLabel = buckets.get(label) ?? [];
		assert.ok(
			oneToOne.has(value),
			`pill「${value}」的標籤「${label}」同時涵蓋 ${sameLabel.length} 個原值` +
				`（${sameLabel.join(" / ")}）——按下去只會篩出 ${value} 這一份，` +
				"畫面上其餘同標籤的文件會憑空消失（HTTP 200、零錯誤）。" +
				"折疊值不得開 pill；要開就得先讓後端投影變成 1:1。",
		);
	}
});

test("B09 pill 上的標籤＝該筆文件在列表列上顯示的標籤", () => {
	for (const value of PILL_VALUES) {
		const pillLabel = INVOICE_DOCUMENT_STATUS_LABEL[value] ?? value;
		const rowLabel = foldInvoiceDocumentStatus(value).label;
		assert.equal(
			pillLabel,
			rowLabel,
			`pill「${value}」上寫「${pillLabel}」，但篩出來的每一列都寫「${rowLabel}」`,
		);
	}
});

test("B09 fold 表覆蓋 CodeMeta 全值域（新增狀態不得靜默落 default）", () => {
	const unhandled = ALL_STATUSES.filter(
		(status) => foldInvoiceDocumentStatus(status).unknown,
	);
	assert.deepEqual(
		unhandled,
		[],
		`這些狀態已在 CodeMeta 值域內卻沒被 foldInvoiceDocumentStatus 顯式處理：` +
			`${unhandled.join(" / ")}。它們會落 default 靜默顯示「處理中」——` +
			"請在 lib/invoices/documentStatus.ts 補 case（順帶決定要不要開 pill）。",
	);
});
