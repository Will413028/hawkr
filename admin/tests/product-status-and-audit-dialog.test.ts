import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import {
	AuditLogSchema,
	AuditOrigin,
} from "@hawkr/api/gen/hawkr/admin/delegation/v1alpha1/delegation_pb";
import { ProductStatus as CatalogProductStatus } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import {
	AuditAction,
	AuditResourceType,
	AuditResult,
	Capability,
	DelegationReason,
	RiskLevel,
} from "@hawkr/api/gen/hawkr/delegation/v1alpha1/delegation_pb";
import { MaterialSymbol } from "@hawkr/icons/material-symbol";
import { getStatusMeta, UNKNOWN_STATUS_META } from "../src/lib/product-status";
import { staticMarkupWithQueries } from "./fixtures/static-markup";

const projectRoot = dirname(dirname(fileURLToPath(import.meta.url)));
const SRC = join(projectRoot, "src");

const PRODUCT_STATUSES = [
	CatalogProductStatus.DRAFT,
	CatalogProductStatus.ACTIVE,
	CatalogProductStatus.ARCHIVED,
];

test("每個 ProductStatus 值都有自己的呈現 token，且三種狀態彼此可分辨", () => {
	const codes = PRODUCT_STATUSES;

	const fellBack = codes.filter(
		(code) => getStatusMeta(code) === UNKNOWN_STATUS_META,
	);
	assert.deepEqual(
		fellBack,
		[],
		`這些 ProductStatus 值沒有呈現 token，會用未知碼的紅底問號渲染：${fellBack.join(", ")}`,
	);

	for (const field of ["className", "badgeVariant"] as const) {
		const used = codes.map((code) => getStatusMeta(code)[field]);
		assert.equal(
			new Set(used).size,
			codes.length,
			`${field} 有重複（${used.join(", ")}）—— 兩個狀態長得一模一樣，讀者分不出來`,
		);
	}
});

test("每個狀態的呈現 token 都對得到真的樣式（不是一個對不到 CSS 的字串）", () => {
	const globals = readFileSync(join(SRC, "app", "globals.css"), "utf8");
	const badgeCss = readFileSync(
		join(SRC, "components", "UI", "StatusBadge.css"),
		"utf8",
	);

	const metas = [
		...PRODUCT_STATUSES.map((code) => getStatusMeta(code)),
		UNKNOWN_STATUS_META,
	];
	const missing: string[] = [];
	for (const meta of metas) {
		if (!globals.includes(`.status-badge.${meta.className} {`)) {
			missing.push(`globals.css 沒有 .status-badge.${meta.className}`);
		}
		if (!badgeCss.includes(`.hk-badge--${meta.badgeVariant} {`)) {
			missing.push(`StatusBadge.css 沒有 .hk-badge--${meta.badgeVariant}`);
		}
		const glyph = renderToStaticMarkup(
			createElement(MaterialSymbol, { name: meta.icon }),
		);
		if (!/<path d="[^"]+"/.test(glyph)) {
			missing.push(
				`icon 不是 @hawkr/icons 有圖形的 Material Symbol：${meta.icon}`,
			);
		}
	}
	assert.deepEqual(missing, [], missing.join("\n"));
});

test("對話框一律 portal 到 body：共用 Dialog 沒有 portal 開關，也沒有人傳", async () => {
	const dialog = readFileSync(
		join(SRC, "components", "UI", "Dialog.tsx"),
		"utf8",
	);
	assert.match(dialog, /createPortal\(scoped, document\.body\)/u);
	assert.doesNotMatch(dialog, /\bportal\??:/u, "Dialog 不該有 portal prop");
	const offenders: string[] = [];
	const walk = (dir: string) => {
		for (const entry of readdirSync(dir, { withFileTypes: true })) {
			const full = join(dir, entry.name);
			if (entry.isDirectory()) walk(full);
			else if (
				entry.name.endsWith(".tsx") &&
				/<Dialog\b[^>]*\bportal\b/u.test(readFileSync(full, "utf8"))
			)
				offenders.push(full);
		}
	};
	walk(SRC);
	assert.deepEqual(offenders, [], "這些檔案還在傳 portal，prop 已移除");
});

test("偵測式本身抓得到「還在傳 portal」", () => {
	const detect = (source: string) => /<Dialog\b[^>]*\bportal\b/u.test(source);
	assert.ok(
		detect('<Dialog variant="operation" portal title="x">'),
		"正例應被判為違規",
	);
	assert.ok(
		!detect('<Dialog variant="operation" title="x">'),
		"反例應被判為合格",
	);
});

const requireFromTest = createRequire(import.meta.url);
requireFromTest.extensions[".css"] = () => {};

const { createElement } = requireFromTest("react") as {
	createElement: (type: unknown, props?: unknown) => unknown;
};
const { renderToStaticMarkup } = requireFromTest("react-dom/server") as {
	renderToStaticMarkup: (element: unknown) => string;
};
const AuditDetailDialog = requireFromTest(
	"../src/features/delegated-operations/components/AuditDetailDialog",
).default as unknown;

const AUDIT_ENTRY = create(AuditLogSchema, {
	id: "7495464541774413824",
	sessionId: "0196a2b0-0000-7000-8000-000000000001",
	createTime: timestampFromDate(new Date("2026-08-18T06:12:00Z")),
	actor: { adminId: "1001", displayName: "王小明" },
	target: {
		storeId: "2685914682",
		storeName: "綠野有機農場",
		sellerAccountId: "2685914682",
	},
	action: AuditAction.PRODUCT_UPDATE,
	riskLevel: RiskLevel.MEDIUM,
	capability: Capability.PRODUCTS_WRITE,
	resourceType: AuditResourceType.PRODUCT,
	resourceId: "7480000000000000000",
	resourceName: "有機小松菜 200g",
	reason: DelegationReason.SELLER_REQUEST,
	caseReference: "CS-20260818-001",
	result: AuditResult.SUCCEEDED,
	resourceVersionBefore: BigInt(18),
	resourceVersionAfter: BigInt(19),
	changedFields: [
		{ field: "origin", label: "產地", before: "", after: "屏東" },
	],
	correlationId: "corr-abc",
	requestId: "req-abc",
	origin: AuditOrigin.INTERACTIVE,
	userAgent: "Mozilla/5.0",
});

const renderAuditDialog = (patch: Record<string, unknown> = {}): string =>
	staticMarkupWithQueries(
		createElement(AuditDetailDialog, {
			entry: { ...AUDIT_ENTRY, ...patch },
			auditRetentionDays: 730,
			onClose: () => {},
		}),
	);

test("稽核內容是 modal，不是會被視窗寬度推到畫面外的側欄", () => {
	const markup = renderAuditDialog();
	assert.match(markup, /role="dialog"/u, "稽核內容沒有 dialog 語意");
	assert.match(
		markup,
		/aria-modal="true"/u,
		"少了 aria-modal，輔助科技仍會把背景整頁讀出來",
	);
	assert.match(
		markup,
		/class="adm-operation-dialog-overlay"/u,
		"沒有遮罩層 ⇒ 背景隔離（useModalIsolation）無處可掛",
	);
});

test("「變更內容（系統紀錄）」是稽核內容的第一個區塊", () => {
	const markup = renderAuditDialog();
	const body = '<div class="adm-operation-dialog-body">';
	const bodyAt = markup.indexOf(body);
	assert.notEqual(
		bodyAt,
		-1,
		"找不到對話框 body —— 版面已改，這支要跟著改不是刪掉",
	);

	assert.ok(
		markup
			.slice(bodyAt + body.length)
			.startsWith('<div class="adm-audit-changed">'),
		`body 的第一個子區塊不是「變更內容」，而是 ${markup.slice(bodyAt + body.length, bodyAt + body.length + 60)}`,
	);
	const changedAt = markup.indexOf("變更內容（系統紀錄）");
	const firstRowAt = markup.indexOf('class="adm-audit-detail-row"');
	assert.notEqual(changedAt, -1);
	assert.notEqual(firstRowAt, -1);
	assert.ok(
		changedAt < firstRowAt,
		`「變更內容」出現在第一個定義列之後（${changedAt} > ${firstRowAt}）—— 它被推回欄位堆裡了`,
	);
	assert.match(markup, /產地/u, "三欄變更表沒有渲染出後端下發的 label");
});

test("只記欄位名的變更寫明未記錄內容，不顯示成前後都是空值", () => {
	const markup = renderAuditDialog({
		changedFields: [
			{ field: "store_name", label: "店家名稱", before: "", after: "" },
		],
	});
	assert.match(
		markup,
		/店家名稱<\/th><td colSpan="2">已變更，未記錄內容<\/td>/u,
	);
});

test("失敗列印出後端下發的失敗原因，沒有就不編一句", () => {
	const withReason = renderAuditDialog({
		result: AuditResult.FAILED,
		failureReason: "資料已被更新，請重新載入後再試",
		changedFields: [],
	});
	assert.match(
		withReason,
		/資料已被更新，請重新載入後再試/u,
		"失敗列沒有印出 failureReason",
	);

	const withoutReason = renderAuditDialog({
		result: AuditResult.FAILED,
		failureReason: "",
		changedFields: [],
	});
	assert.doesNotMatch(
		withoutReason,
		/未知錯誤|操作失敗/u,
		"前端自己編了一句說明 —— 那會蓋掉唯一追得到的線索",
	);
});

test("稽核內容對話框走共用 Dialog（a11y 三件套在 Dialog 內），且只在選中某一列之後才掛載", () => {
	const dialog = readFileSync(
		join(SRC, "features/delegated-operations/components/AuditDetailDialog.tsx"),
		"utf8",
	);
	assert.match(dialog, /import \{ Dialog \} from "@\/components\/UI"/u);
	assert.match(dialog, /<Dialog\b/u);

	const console_ = readFileSync(
		join(
			SRC,
			"features/delegated-operations/components/SessionAuditConsole.tsx",
		),
		"utf8",
	);
	assert.match(
		console_,
		/\{selected && \(\s*<AuditDetailDialog/u,
		"稽核內容對話框不是條件渲染 —— 它會在首屏就掛載，踩破 Dialog portal 的 SSR 前提",
	);
});
