import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join, relative } from "node:path";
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
import * as codemeta from "../src/lib/codemeta";
import { toOptions } from "../src/lib/codemeta";
import { getStatusMeta, UNKNOWN_STATUS_META } from "../src/lib/product-status";

const projectRoot = dirname(dirname(fileURLToPath(import.meta.url)));
const SRC = join(projectRoot, "src");

const EXCLUDED_DIRS = [join(SRC, "lib", "codemeta")];

const SECOND_COPY = /"(\d{1,4})"\s*:\s*"([^"\\\n]*[一-鿿][^"\\\n]*)"/g;

function collectSourceFiles(dir: string): string[] {
	const out: string[] = [];
	for (const entry of readdirSync(dir, { withFileTypes: true })) {
		const full = join(dir, entry.name);
		if (EXCLUDED_DIRS.some((d) => full.startsWith(d))) continue;
		if (entry.isDirectory()) {
			out.push(...collectSourceFiles(full));
		} else if (/\.tsx?$/.test(entry.name)) {
			out.push(full);
		}
	}
	return out;
}

test("src/ 沒有任何手寫的「數字碼 → 中文標籤」對照表", () => {
	const offenders: string[] = [];
	for (const file of collectSourceFiles(SRC)) {
		const source = readFileSync(file, "utf8");
		for (const m of source.matchAll(SECOND_COPY)) {
			const line = source.slice(0, m.index).split("\n").length;
			offenders.push(
				`${relative(projectRoot, file)}:${line}  "${m[1]}": "${m[2]}"`,
			);
		}
	}
	assert.deepEqual(
		offenders,
		[],
		[
			"發現手寫的碼值→標籤對照：",
			...offenders,
			"",
			"標籤一律從 @/lib/codemeta 的生成物查：codeLabel(XXX_LABEL, code)。",
			"若該碼表還沒生給 ADM，是把 enum 名加進 backend `generate.sh` 的 ADMIN_ENUMS",
			"再重新生成 + 覆蓋，不是在這裡手寫一份。",
			"（顏色 / icon 這類後端不下發的呈現層對照不受此限——它們的值不是中文標籤。）",
		].join("\n"),
	);
});

test("偵測式本身有鑑別力（能抓到一個刻意造出來的第二份碼表）", () => {
	const planted = 'const X = {\n\t"0": "待付款",\n\t"10": "已付款",\n};';
	const hits = [...planted.matchAll(SECOND_COPY)];
	assert.equal(hits.length, 2, "偵測式抓不到已知的違規樣本");
	assert.equal(hits[0][2], "待付款");

	const legit =
		'const S = {\n\t"0": { variant: "pending" },\n\t"10": "approved",\n};';
	assert.deepEqual([...legit.matchAll(SECOND_COPY)], [], "誤報了呈現層對照表");
});

test("toOptions 不會漏掉 order 沒列到的值域（新增碼值不會從下拉靜默消失）", () => {
	const map = { A: "甲", B: "乙", C: "丙" };
	assert.deepEqual(toOptions(map, ["C", "A"]), [
		["C", "丙"],
		["A", "甲"],
		["B", "乙"],
	]);
});

const GENERATED_ENUMS: Array<{ name: string; values: Set<string> }> =
	Object.entries(codemeta)
		.filter(
			([name, value]) =>
				/^[A-Z][A-Za-z]+$/.test(name) &&
				value !== null &&
				typeof value === "object",
		)
		.map(([name, value]) => ({
			name,
			values: new Set(Object.values(value as Record<string, string>)),
		}));

const NUMERIC_KEY = /"(\d{1,5})"\s*:/g;

interface PartialTable {
	enumName: string;
	present: string[];
	missing: string[];
}

function findPartialTables(source: string): PartialTable[] {
	const keys = new Set([...source.matchAll(NUMERIC_KEY)].map((m) => m[1]));
	if (keys.size === 0) return [];

	const scored = GENERATED_ENUMS.map((e) => ({
		enumName: e.name,
		present: [...e.values].filter((v) => keys.has(v)),
		missing: [...e.values].filter((v) => !keys.has(v)),
	}));
	if (scored.some((s) => s.present.length > 0 && s.missing.length === 0)) {
		return [];
	}
	return scored.filter((s) => s.present.length >= 3);
}

test("src/ 沒有任何「以碼值為鍵但漏掉值域成員」的對照表", () => {
	const offenders: string[] = [];
	for (const file of collectSourceFiles(SRC)) {
		const source = readFileSync(file, "utf8");
		for (const hit of findPartialTables(source)) {
			offenders.push(
				`${relative(projectRoot, file)}  ${hit.enumName} 少了 ${hit.missing.join(", ")}（已列 ${hit.present.join(", ")}）`,
			);
		}
	}
	assert.deepEqual(
		offenders,
		[],
		[
			"以下檔案用碼值當鍵、卻沒有把值域收齊：",
			...offenders,
			"",
			"漏掉的那個值會靜靜落進 fallback —— 不會編譯錯、不會測試紅，只在那種資料",
			"真的出現時才在畫面上現形（`product-status.ts` 漏 4002 就是這樣過了很久）。",
			"把缺的值補上；若某個值在這一頁確實不可能出現，也要明確列出來並寫清楚它的呈現，",
			"不要留給 fallback 決定。",
		].join("\n"),
	);
});

test("殘缺碼表偵測式本身有鑑別力", () => {
	const planted = [
		"const M = {",
		'\t"4001": { className: "pending" },',
		'\t"4003": { className: "disabled" },',
		'\t"4004": { className: "approved" },',
		"};",
	].join("\n");
	const hits = findPartialTables(planted);
	assert.ok(
		hits.some(
			(h) => h.enumName === "ProductStatus" && h.missing.includes("4002"),
		),
		`抓不到已知的殘缺樣本，實際命中：${JSON.stringify(hits)}`,
	);

	assert.deepEqual(
		findPartialTables(
			planted.replace('\t"4003"', '\t"4002": { className: "info" },\n\t"4003"'),
		),
		[],
		"完整的呈現層對照被誤判成違規",
	);
	assert.deepEqual(
		findPartialTables('const T = {\n\t"4001": "a",\n\t"4004": "b",\n};'),
		[],
		"兩個鍵的子集被誤判成違規",
	);
});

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
	confirmTime: timestampFromDate(new Date("2026-08-18T06:12:03Z")),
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
	renderToStaticMarkup(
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

const IDENT_KEY = /(?:^|[{,;\s])([A-Z][A-Z0-9_]{2,})\s*:/gm;

function braceBlocks(source: string): { body: string; open: number }[] {
	const out: { body: string; open: number }[] = [];
	const opens: number[] = [];
	for (let i = 0; i < source.length; i++) {
		if (source[i] === "{") {
			opens.push(i);
		} else if (source[i] === "}" && opens.length > 0) {
			const open = opens.pop() as number;
			out.push({ body: source.slice(open + 1, i), open });
		}
	}
	return out;
}

function isExhaustivelyTypedRecord(source: string, open: number): boolean {
	const before = source.slice(Math.max(0, open - 200), open);
	return /Record<\s*([A-Za-z_$][\w$]*)\s*,[^<>]*>\s*=\s*$/.test(before)
		? !/Record<\s*string\s*,/.test(before.slice(before.lastIndexOf("Record<")))
		: false;
}

function incompleteDomains(keys: Set<string>): PartialTable[] {
	if (keys.size === 0) return [];
	return GENERATED_ENUMS.map((e) => ({
		enumName: e.name,
		present: [...e.values].filter((v) => keys.has(v)),
		missing: [...e.values].filter((v) => !keys.has(v)),
	})).filter((s) => s.present.length >= 3 && s.missing.length > 0);
}

function findPartialStringTables(source: string): PartialTable[] {
	const out: PartialTable[] = [];
	const seen = new Set<string>();
	for (const block of braceBlocks(source)) {
		if (isExhaustivelyTypedRecord(source, block.open)) continue;
		const keys = new Set([...block.body.matchAll(IDENT_KEY)].map((m) => m[1]));
		for (const hit of incompleteDomains(keys)) {
			if (seen.has(hit.enumName)) continue;
			seen.add(hit.enumName);
			out.push(hit);
		}
	}
	return out;
}

test("src/ 沒有任何「以字串碼值為鍵但漏掉值域成員」的對照表", () => {
	const offenders: string[] = [];
	for (const file of collectSourceFiles(SRC)) {
		for (const hit of findPartialStringTables(readFileSync(file, "utf8"))) {
			offenders.push(
				`${relative(projectRoot, file)}  ${hit.enumName} 少了 ${hit.missing.join(", ")}（已列 ${hit.present.join(", ")}）`,
			);
		}
	}
	assert.deepEqual(
		offenders,
		[],
		[
			"以下物件用字串碼值當鍵、卻沒有把值域收齊：",
			...offenders,
			"",
			"標籤一律 codeLabel(XXX_LABEL, code)；呈現 token（顏色 / icon）這類後端不下發的",
			"對照表可以留在前端，但鍵要寫成 [XxxEnum.MEMBER] 的計算鍵形式，值域改了才會跟著壞。",
		].join("\n"),
	);
});

test("型別已保證窮盡的表不報，但 Record<string, …> 不是後門", () => {
	const domain = GENERATED_ENUMS.find(
		(e) =>
			[...e.values].length >= 5 &&
			[...e.values].every((v) => /^[A-Z][A-Z0-9_]{2,}$/.test(v)),
	);
	assert.ok(domain, "需要一個 ≥5 個 UPPER_SNAKE 值的值域來造樣本");
	const threeKeys = [...domain.values].slice(0, 3);

	const typed = [
		`const LABELS: Record<SomeLocalUnion, string> = {`,
		...threeKeys.map((k) => `\t${k}: "x",`),
		"};",
	].join("\n");
	assert.deepEqual(
		findPartialStringTables(typed),
		[],
		"帶具名型別註記的表：TypeScript 已保證窮盡，漏成員在結構上不可能，不得回報",
	);

	const loophole = [
		`const LABELS: Record<string, string> = {`,
		...threeKeys.map((k) => `\t${k}: "x",`),
		"};",
	].join("\n");
	assert.ok(
		findPartialStringTables(loophole).some((h) => h.enumName === domain.name),
		"Record<string, …> 是任何物件都能戴的帽子，放行它等於讓手抄表加一行註記就規避 gate",
	);
});

test("字串碼表偵測式本身有鑑別力", () => {
	const planted = [
		"const STATUS_LABELS = {",
		'\tPENDING: "待處理",',
		'\tRESOLVED_HIDDEN: "已隱藏",',
		'\tRESOLVED_WARNED: "已警告",',
		'\tRESOLVED_BANNED: "已停權",',
		'\tDISMISSED: "已駁回",',
		"};",
	].join("\n");
	assert.ok(
		findPartialStringTables(planted).some(
			(h) => h.enumName === "ReportStatus" && h.missing.includes("APPEALED"),
		),
		`抓不到檢舉頁真正出過的那張殘缺表，實際命中：${JSON.stringify(findPartialStringTables(planted))}`,
	);

	assert.deepEqual(
		findPartialStringTables(
			[
				"const D = {",
				'\tHIDE_TARGET: "將被檢舉內容下架",',
				'\tWARN_USER: "記錄警告",',
				'\tBAN_USER: "停權帳號",',
				'\tDISMISS: "駁回檢舉，內容保留",',
				"};",
			].join("\n"),
		),
		[],
		"收齊的操作說明表被誤判成違規",
	);
	assert.ok(
		findPartialStringTables(
			[
				"const D = {",
				'\tHIDE_TARGET: "a",',
				'\tWARN_USER: "b",',
				'\tBAN_USER: "c",',
				'\tDISMISS: "d",',
				"};",
				planted,
			].join("\n"),
		).some((h) => h.enumName === "ReportStatus"),
		"收齊的表把同檔另一張殘缺表的告警吃掉了",
	);
	assert.deepEqual(
		findPartialStringTables(
			'switch (s) {\ncase "PENDING":\ncase "DISMISSED":\ncase "RESOLVED_HIDDEN":\nbreak;\n}',
		),
		[],
		"switch 的 case 標籤被誤判成對照表",
	);
});

const OPTION_VALUE = /<option\s+value="([^"]+)"/g;

test("src/ 沒有任何「手寫 <option> 卻漏掉值域成員」的下拉", () => {
	const offenders: string[] = [];
	for (const file of collectSourceFiles(SRC)) {
		const source = readFileSync(file, "utf8");
		const values = new Set([...source.matchAll(OPTION_VALUE)].map((m) => m[1]));
		for (const hit of incompleteDomains(values)) {
			offenders.push(
				`${relative(projectRoot, file)}  ${hit.enumName} 少了 ${hit.missing.join(", ")}（已列 ${hit.present.join(", ")}）`,
			);
		}
	}
	assert.deepEqual(
		offenders,
		[],
		[
			"以下下拉手寫了碼值選項卻沒收齊值域：",
			...offenders,
			"",
			"漏掉的那個值不只是「顯示不出來」——那筆資料在這一頁**篩不出來**，",
			"等於功能缺一塊而畫面上毫無痕跡。改成 toOptions(XXX_LABEL).map(…)。",
		].join("\n"),
	);
});

test("下拉偵測式本身有鑑別力", () => {
	const planted = [
		'<option value="">全部狀態</option>',
		'<option value="PENDING">待處理</option>',
		'<option value="RESOLVED_HIDDEN">已隱藏</option>',
		'<option value="RESOLVED_WARNED">已警告</option>',
		'<option value="RESOLVED_BANNED">已停權</option>',
		'<option value="DISMISSED">已駁回</option>',
	].join("\n");
	const values = new Set([...planted.matchAll(OPTION_VALUE)].map((m) => m[1]));
	assert.ok(
		incompleteDomains(values).some(
			(h) => h.enumName === "ReportStatus" && h.missing.includes("APPEALED"),
		),
		"抓不到檢舉頁真正出過的那組殘缺下拉",
	);
	assert.deepEqual(
		incompleteDomains(
			new Set(
				[
					...'<option value="low">低</option>\n<option value="high">高</option>\n<option value="critical">危急</option>'.matchAll(
						OPTION_VALUE,
					),
				].map((m) => m[1]),
			),
		),
		[],
		"非 CodeMeta 的自訂選項被誤判成殘缺值域",
	);
});
