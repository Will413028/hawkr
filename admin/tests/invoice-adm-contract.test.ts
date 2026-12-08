import assert from "node:assert/strict";
import { readdir, readFile } from "node:fs/promises";
import test from "node:test";
import {
	ACTION_CONFLICT_CODES,
	COMPLAINT_ACTION_ALLOWED_FROM,
	COMPLAINT_ACTION_CONSEQUENCE,
	COMPLAINT_ACTION_DECIDE_RESOLVED,
	COMPLAINT_ACTION_DECIDE_VIOLATION,
	COMPLAINT_ACTION_LABEL,
	COMPLAINT_ACTION_ORDER,
	COMPLAINT_ACTION_RECOMMEND_SUSPENSION,
	COMPLAINT_ACTION_REMIND_SELLER,
	COMPLAINT_ACTION_REQUEST_REWORK,
	RECEIPT_AUTH_SIGNABLE_STATUSES,
	TAX_APPROVAL_RECEIPT_AUTH_MISSING_CODE,
	TAX_DECISION_ALLOWED_FROM,
	TAX_DECISION_ORDER,
	TAX_EXTENSION_APPROVE,
	TAX_EXTENSION_DEFAULT_DAYS,
	TAX_EXTENSION_MAX_DAYS,
	TAX_EXTENSION_REJECT,
	taxDecisionBlockedByReceiptAuth,
} from "../src/features/invoices/admin-actions";
import {
	INVOICE_OPERATION_STATUS_BADGE_VARIANT,
	TAX_REVIEW_STATUS_BADGE_VARIANT,
} from "../src/features/invoices/badge-variants";
import {
	KPI_META,
	KPI_ORDER,
	kpiDisplayValue,
	kpiMetaOf,
} from "../src/features/invoices/overview";
import {
	deadlineDisplay,
	PENDING_REVIEW_STATUSES,
	TAX_REVIEW_FILTER_VALUES,
} from "../src/features/invoices/tax-reviews";
import {
	InvoiceOperationStatus,
	SellerTaxReviewDecision,
	SellerTaxReviewStatus,
} from "../src/lib/codemeta";

const EXPECTED_KPI_KEYS = [
	"pending_tax_reviews",
	"near_deadline",
	"provider_errors",
	"pending_jobs",
	"needs_manual",
	"open_complaints",
	"overdue_complaints",
	"suspended_sellers",
];

const EXPECTED_FILTERS = [
	"",
	"NEW",
	"SUPPLEMENT_REQUIRED",
	"UNDER_REVIEW",
	"NEAR_DEADLINE",
	"EXTENDED",
	"EXPIRED",
];

test("A01：8 個 KPI key 逐字相同且順序固定", () => {
	assert.deepEqual(KPI_ORDER, EXPECTED_KPI_KEYS);
});

test("A01：四張『集合口徑』的卡不得帶單值篩選", () => {
	for (const key of [
		"pending_tax_reviews",
		"provider_errors",
		"pending_jobs",
		"open_complaints",
	]) {
		assert.equal(
			KPI_META[key].href?.includes("?"),
			false,
			`${key} 的導向不得帶 query`,
		);
	}
	assert.match(KPI_META.near_deadline.href ?? "", /\?filter=NEAR_DEADLINE$/u);
	assert.match(KPI_META.overdue_complaints.href ?? "", /\?tab=OVERDUE$/u);
});

test("A01：停權卡導向商家清單的停權篩選，說明指向商家詳情的措施歷史（沒有違規頁）", () => {
	assert.equal(
		KPI_META.suspended_sellers.href,
		"/admin/merchants?filter=suspended",
	);
	assert.equal(
		KPI_META.suspended_sellers.note,
		"點擊後看到的是全部停權中的賣家；個別賣家的措施請到商家詳情的「措施歷史」查看。",
	);
});

test("A01：未知 KPI key 落 default 分支（不是白畫面、不是靜默消失）", () => {
	const meta = kpiMetaOf("brand_new_kpi_from_backend");
	assert.equal(meta.label, "brand_new_kpi_from_backend");
	assert.equal(meta.variant, "default");
	assert.equal(meta.href, undefined, "未知 KPI 不得有導向（導去哪都是猜的）");
});

test("A01：KPI 空字串是『取不到』不是 0", () => {
	assert.equal(kpiDisplayValue("", false), "取不到");
	assert.equal(kpiDisplayValue("0", false), "0");
	assert.equal(kpiDisplayValue("12", true), "--");
});

test("A02：六個 filter 值逐字相同（打錯不報錯，只會回全部）", () => {
	assert.deepEqual([...TAX_REVIEW_FILTER_VALUES], EXPECTED_FILTERS);
});

test("A02：期限分級與文字（顏色不得是唯一訊號）", () => {
	assert.deepEqual(deadlineDisplay("42"), { text: "剩 42 天", tone: "" });
	assert.deepEqual(deadlineDisplay("7"), { text: "剩 7 天", tone: "warning" });
	assert.deepEqual(deadlineDisplay("0"), { text: "剩 0 天", tone: "warning" });
	assert.deepEqual(deadlineDisplay("-2"), {
		text: "已逾期 2 天",
		tone: "danger",
	});
	assert.deepEqual(deadlineDisplay(""), {
		text: "處理期限計算中",
		tone: "",
	});
});

test("A02：佇列顯示收據代製授權，而且未授權要看得出來", async () => {
	const src = await readFile(
		new URL("../src/app/admin/invoices/tax-reviews/page.tsx", import.meta.url),
		"utf8",
	);
	assert.match(src, /item\.receiptAuthorized/u, "A02 沒有讀 receiptAuthorized");
	assert.match(src, /尚未授權/u, "未授權沒有文字，只有顏色不是可及的訊號");
	assert.match(src, /已授權/u);
	const headers = [...src.matchAll(/<th>/gu)].length;
	const colSpan = src.match(/colSpan=\{(\d+)\}/u);
	assert.ok(colSpan, "找不到空狀態列的 colSpan");
	assert.equal(
		Number(colSpan[1]),
		headers,
		`colSpan=${colSpan[1]} 與表頭 ${headers} 欄對不上`,
	);
});

test("A02：待審狀態集合等於 A01 pending_tax_reviews 的口徑", () => {
	assert.deepEqual([...PENDING_REVIEW_STATUSES].sort(), [
		"SELF_ISSUE_PENDING",
		"SUBMITTED",
		"SUPPLEMENT_REQUIRED",
		"UNDER_REVIEW",
	]);
});

test("顏色表：job 狀態 20 值與 CodeMeta 鍵集合相等", () => {
	assert.deepEqual(
		Object.keys(INVOICE_OPERATION_STATUS_BADGE_VARIANT).sort(),
		Object.keys(InvoiceOperationStatus).sort(),
	);
});

test("顏色表：稅務審核狀態 ＝ CodeMeta 的全部值（含 NOT_STARTED）", () => {
	assert.deepEqual(
		Object.keys(TAX_REVIEW_STATUS_BADGE_VARIANT).sort(),
		Object.keys(SellerTaxReviewStatus).sort(),
	);
});

test("A01／A02 不得自動輪詢（限流桶與該管理員的其他請求共用）", async () => {
	const sources = await Promise.all([
		readFile("src/app/admin/invoices/page.tsx", "utf8"),
		readFile("src/app/admin/invoices/tax-reviews/page.tsx", "utf8"),
	]);
	for (const source of sources) {
		assert.doesNotMatch(source, /refetchInterval\s*:/u);
		assert.doesNotMatch(source, /setInterval\(/u);
	}
});

test("Sidebar 有登記發票分組，且總覽帶 exact（沒有 gate 守這件事）", async () => {
	const sidebar = await readFile("src/components/Layout/Sidebar.tsx", "utf8");
	assert.match(sidebar, /section: "發票 \/ 稅務"/u);
	for (const href of [
		"/admin/invoices",
		"/admin/invoices/tax-reviews",
		"/admin/invoices/provider-accounts",
		"/admin/invoices/jobs",
		"/admin/invoices/complaints",
		"/admin/invoices/documents",
		"/admin/invoices/audit-logs",
	]) {
		assert.ok(sidebar.includes(`href: "${href}"`), `Sidebar 缺 ${href}`);
	}
	const overviewEntry = sidebar.slice(
		sidebar.indexOf('href: "/admin/invoices",'),
	);
	assert.match(
		overviewEntry.slice(0, 200),
		/exact: true/u,
		"/admin/invoices 必須帶 exact: true",
	);
});

test("StateRow 三態齊全：error 不得被吞成『暫無資料』", async () => {
	const source = await readFile("src/components/UI/StateRow.tsx", "utf8");
	assert.match(source, /error: unknown/u, "error 必須是必填參數");
	assert.match(source, /role="alert"/u);
	assert.match(source, /onRetry/u);
	for (const path of [
		"src/app/admin/invoices/page.tsx",
		"src/app/admin/invoices/tax-reviews/page.tsx",
	]) {
		const page = await readFile(path, "utf8");
		assert.match(page, /isError/u, `${path} 沒有解構 isError`);
		assert.match(page, /error=\{isError \? error : null\}/u);
	}
});

test("ApiClientError 帶得動 envelope 的 data（preserveData 家族的價值全在裡面）", async () => {
	const [errorSource, apiSource] = await Promise.all([
		readFile("src/services/api-error.ts", "utf8"),
		readFile("src/services/api.ts", "utf8"),
	]);
	assert.match(errorSource, /readonly data\?: unknown/u);
	const bizThrow = apiSource.slice(apiSource.indexOf("if (data.code !== 0)"));
	assert.match(bizThrow.slice(0, 500), /data\.traceId,\s*\n\s*data\.data,/u);
});

import {
	COMPLAINT_STATUS_BADGE_VARIANT,
	PROVIDER_ACCOUNT_STATUS_BADGE_VARIANT,
} from "../src/features/invoices/badge-variants";
import {
	COMPLAINT_SORT_VALUES,
	COMPLAINT_TAB_VALUES,
} from "../src/features/invoices/complaints";
import { JOB_TAB_VALUES, JOB_TABS } from "../src/features/invoices/jobs";
import {
	DEACTIVATABLE_STATUSES,
	HEALTH_CHECK_HIDDEN_STATUSES,
	PROVIDER_SYNC_TIMEOUT_MS,
	REACTIVATABLE_STATUSES,
	REVOCABLE_STATUSES,
} from "../src/features/invoices/provider-actions";
import {
	InvoiceComplaintStatus,
	InvoiceProviderAccountStatus,
} from "../src/lib/codemeta";

const INVOICE_PAGES = {
	a03: "src/app/admin/invoices/tax-reviews/[storeId]/page.tsx",
	a04List: "src/app/admin/invoices/provider-accounts/page.tsx",
	a04Detail: "src/app/admin/invoices/provider-accounts/[storeId]/page.tsx",
	a05: "src/app/admin/invoices/jobs/page.tsx",
	a06: "src/app/admin/invoices/jobs/[jobId]/page.tsx",
	a07: "src/app/admin/invoices/complaints/page.tsx",
	a08: "src/app/admin/invoices/complaints/[complaintId]/page.tsx",
	a13: "src/app/admin/invoices/documents/[documentId]/page.tsx",
} as const;

const A04_DIALOGS = [
	"src/app/admin/invoices/provider-accounts/[storeId]/ProviderDeactivateDialog.tsx",
	"src/app/admin/invoices/provider-accounts/[storeId]/ProviderReactivateDialog.tsx",
	"src/app/admin/invoices/provider-accounts/[storeId]/ProviderRevokeDialog.tsx",
];

function stripComments(source: string): string {
	let out = "";
	let state: "code" | "line" | "block" | "'" | '"' | "`" = "code";
	for (let i = 0; i < source.length; i++) {
		const c = source[i];
		const next = source[i + 1];
		if (state === "code") {
			if (c === "/" && next === "/") {
				state = "line";
				i++;
			} else if (c === "/" && next === "*") {
				state = "block";
				i++;
			} else {
				if (c === "'" || c === '"' || c === "`") state = c;
				out += c;
			}
			continue;
		}
		if (state === "line") {
			if (c === "\n") {
				state = "code";
				out += c;
			}
			continue;
		}
		if (state === "block") {
			if (c === "*" && next === "/") {
				state = "code";
				i++;
			} else if (c === "\n") {
				out += c;
			}
			continue;
		}
		out += c;
		if (c === "\\") {
			out += next ?? "";
			i++;
		} else if (c === state) {
			state = "code";
		}
	}
	return out;
}

const readCode = async (path: string) =>
	stripComments(await readFile(path, "utf8"));

function squash(code: string): string {
	return code
		.replace(/\s+/gu, " ")
		.replace(/\s*([()[\]{}])\s*/gu, "$1")
		.trim()
		.replace(/,(?=[)\]}]|$)/gu, "");
}

function callArguments(source: string, name: string): string[] {
	const calls: string[] = [];
	const start = new RegExp(`(?<![\\w$.])${name}\\(`, "gu");
	for (const match of source.matchAll(start)) {
		const from = match.index + match[0].length;
		let depth = 1;
		let quote: string | null = null;
		let at = from;
		for (; at < source.length && depth > 0; at++) {
			const c = source[at];
			if (quote) {
				if (c === "\\") at++;
				else if (c === quote) quote = null;
			} else if (c === "'" || c === '"' || c === "`") quote = c;
			else if (c === "(") depth++;
			else if (c === ")") depth--;
		}
		calls.push(squash(source.slice(from, at - 1)));
	}
	return calls;
}

test("callArguments 取出呼叫的引數：不受換行、結尾逗號、字串裡的括號影響；不把別的名字算進來", () => {
	const source = [
		"setTarget({ id: 1 });",
		"setTarget(",
		"  { id: pick(a, b), label: 'x)' },",
		");",
		"obj.setTarget(9);",
		"resetTarget(8);",
		"setTarget(null);",
	].join("\n");
	assert.deepEqual(
		callArguments(source, "setTarget"),
		["{ id: 1 }", "{ id: pick(a, b), label: 'x)' }", "null"].map(squash),
	);
});

test("stripComments 只剝註解，不會多吃真正的 code", () => {
	const source = [
		"// 說明裡提到 `internal/grpc/*.proto` 的 rpc 清單",
		'const live = { method: "POST" };',
		"/* 這是真的區塊註解 */",
		'const url = "https://example.com/x";',
		'const literal = "/* 這在字串裡，不是註解 */";',
		"const tail = 1;",
	].join("\n");

	const out = stripComments(source);

	assert.match(out, /method: "POST"/u, "行註解裡的 /* 把後面的 code 吃掉了");
	assert.match(out, /const tail = 1;/u);
	assert.doesNotMatch(out, /說明裡提到/u);
	assert.doesNotMatch(out, /這是真的區塊註解/u);
	assert.match(out, /https:\/\/example\.com/u);
	assert.match(out, /這在字串裡/u);
});

test("A05：六個分頁的聯集 ＝ InvoiceOperationStatus 的 20 值", () => {
	const union = JOB_TABS.flatMap((tab) => tab.statuses);
	assert.deepEqual(
		[...union].sort(),
		Object.values(InvoiceOperationStatus).sort(),
		"漏一個值 ⇒ 那個狀態的 job 在六頁裡都看不到（不是報錯，是消失）",
	);
});

test("A05：六個分頁兩兩交集為空，且分割數為 4+2+3+7+2+2", () => {
	const seen = new Map<string, string>();
	for (const tab of JOB_TABS) {
		for (const status of tab.statuses) {
			const previous = seen.get(status);
			assert.equal(
				previous,
				undefined,
				`${status} 同時落在 ${previous} 與 ${tab.value} ⇒ 同一筆會出現在兩頁，ADM 會處理兩次`,
			);
			seen.set(status, tab.value);
		}
	}
	assert.deepEqual(
		JOB_TABS.map((tab) => tab.statuses.length),
		[4, 2, 3, 7, 2, 2],
	);
});

test("A05：三個容易寫反的歸類", () => {
	const tabOf = (status: string) =>
		JOB_TABS.find((tab) => tab.statuses.includes(status))?.value;

	assert.equal(
		tabOf(InvoiceOperationStatus.WAITING_CONFIRMATION),
		"NEEDS_MANUAL",
	);
	assert.equal(
		tabOf(InvoiceOperationStatus.SELLER_ACTION_REQUIRED),
		"NEEDS_ATTENTION",
	);
	assert.equal(tabOf(InvoiceOperationStatus.CANCEL_REQUESTED), "NEEDS_MANUAL");
});

test("A05：SELLER_ACTION_REQUIRED 的 badge 必須與 FAILED_PERMANENT 不同色", () => {
	assert.notEqual(
		INVOICE_OPERATION_STATUS_BADGE_VARIANT[
			InvoiceOperationStatus.SELLER_ACTION_REQUIRED
		],
		INVOICE_OPERATION_STATUS_BADGE_VARIANT[
			InvoiceOperationStatus.FAILED_PERMANENT
		],
	);
});

test("A05：分頁名只當 tab query 用，不拿去比對 job 狀態", async () => {
	const source = await readCode(INVOICE_PAGES.a05);
	for (const name of JOB_TAB_VALUES) {
		assert.doesNotMatch(
			source,
			new RegExp(`(?:status|Status)\\s*===\\s*"${name}"`, "u"),
			`${name} 是分頁名不是狀態值`,
		);
	}
});

test("A05：五個不在列表 DTO 上的欄名一律不得出現", async () => {
	const source = await readCode(INVOICE_PAGES.a05);
	for (const field of [
		"paidAt",
		"invoiceMode",
		"fulfillmentMode",
		"totalAmount",
		"shipmentStatus",
	]) {
		assert.doesNotMatch(
			source,
			new RegExp(`\\b${field}\\b`, "u"),
			`${field} 不在端點 50 的回應上`,
		);
	}
});

test("A06：不得把分頁名／結果簡稱當成 job 狀態字面值", async () => {
	const source = await readCode(INVOICE_PAGES.a06);
	assert.doesNotMatch(
		source,
		/'(SELF_ISSUED_REPORTED|COMPLETED|CANCELLED)'|"(SELF_ISSUED_REPORTED|COMPLETED|CANCELLED)"/u,
	);
});

test("A06：job 摘要顯示不影響出貨的通知", async () => {
	const source = await readCode(INVOICE_PAGES.a06);
	assert.match(
		source,
		/job\.shipmentUnaffectedNotice\s*\?\s*\(\s*<p role="status" className="invoice-field__value">\s*\{job\.shipmentUnaffectedNotice\}/,
	);
});

test("A04：provider 顏色表 ＝ CodeMeta 的 13 值，且不含 SUSPENDING", () => {
	assert.deepEqual(
		Object.keys(PROVIDER_ACCOUNT_STATUS_BADGE_VARIANT).sort(),
		Object.values(InvoiceProviderAccountStatus).sort(),
	);
	assert.equal(PROVIDER_ACCOUNT_STATUS_BADGE_VARIANT.SUSPENDING, undefined);
	assert.equal(
		PROVIDER_ACCOUNT_STATUS_BADGE_VARIANT[
			InvoiceProviderAccountStatus.PROVIDER_UNAVAILABLE
		],
		"warning",
	);
	assert.notEqual(
		PROVIDER_ACCOUNT_STATUS_BADGE_VARIANT[
			InvoiceProviderAccountStatus.NOT_STARTED
		],
		PROVIDER_ACCOUNT_STATUS_BADGE_VARIANT[
			InvoiceProviderAccountStatus.CONFIG_ERROR
		],
	);
});

test("A07：申訴顏色表 ＝ CodeMeta 的 7 值，不多收兩個不存在的狀態", () => {
	assert.deepEqual(
		Object.keys(COMPLAINT_STATUS_BADGE_VARIANT).sort(),
		Object.values(InvoiceComplaintStatus).sort(),
	);
	for (const ghost of ["PLATFORM_ASSIST_REQUESTED", "REOPENED"]) {
		assert.equal(
			COMPLAINT_STATUS_BADGE_VARIANT[ghost],
			undefined,
			`${ghost} 不在 chk_invcomp_status 的值域裡`,
		);
	}
});

test("A07：五個分頁與兩個排序值逐字相同", () => {
	assert.deepEqual(COMPLAINT_TAB_VALUES, [
		"AWAITING_SELLER",
		"SELLER_RESPONDED",
		"ADM_REVIEW",
		"OVERDUE",
		"CLOSED",
	]);
	assert.deepEqual(COMPLAINT_SORT_VALUES, ["due_at_asc", "created_at_desc"]);
});

test("A07：逾期橫幅的筆數來自獨立查詢，不是數當前分頁的 records", async () => {
	const source = await readCode(INVOICE_PAGES.a07);
	assert.match(source, /tab=OVERDUE&page=1&page_size=1/u);
	assert.match(source, /"overdueCount"/u);
	assert.doesNotMatch(source, /合計/u);
});

test("四張顏色表都不是 exhaustive：未知值查得到 undefined，由頁面的 ?? 接住", () => {
	for (const map of [
		INVOICE_OPERATION_STATUS_BADGE_VARIANT,
		TAX_REVIEW_STATUS_BADGE_VARIANT,
		PROVIDER_ACCOUNT_STATUS_BADGE_VARIANT,
		COMPLAINT_STATUS_BADGE_VARIANT,
	]) {
		assert.equal(map.__A_VALUE_THE_FRONTEND_DOES_NOT_KNOW__, undefined);
	}
});

test("每一頁的 badge 查表都有 ?? 兜底", async () => {
	for (const [name, path] of Object.entries(INVOICE_PAGES)) {
		const source = await readCode(path);
		const lookups = source.match(/_BADGE_VARIANT\[[^\]]+\]/gu) ?? [];
		if (lookups.length === 0) continue;
		assert.match(
			source,
			/_BADGE_VARIANT\[[\s\S]{0,120}?\]\s*\?\?/u,
			`${name}（${path}）的顏色查表沒有 ?? 兜底`,
		);
	}
});

const ADM_INVOICE_WRITE_SEGMENTS = [
	"actions",
	"approvals",
	"cancellations",
	"deactivations",
	"decisions",
	"extensions",
	"health_checks",
	"issuances",
	"manual_results",
	"manual_unlocks",
	"notification_resends",
	"reactivations",
	"retries",
	"revocations",
];

const PAGE_WRITE_TARGETS: Partial<
	Record<keyof typeof INVOICE_PAGES, string[]>
> = {
	a04Detail: ["deactivations", "health_checks", "reactivations", "revocations"],
	a03: ["decisions", "extensions"],
	a06: [
		"approvals",
		"cancellations",
		"manual_results",
		"manual_unlocks",
		"retries",
	],
	a08: ["actions"],
	a13: ["notification_resends"],
};

const WRITE_CALL =
	/\bapi\.(?:post|put|patch|delete)\s*[<(]|method:\s*"(?:POST|PUT|PATCH|DELETE)"/u;

function writeSegmentsIn(source: string): string[] {
	return ADM_INVOICE_WRITE_SEGMENTS.filter((seg) =>
		new RegExp(`(?:/|["'])${seg}\\b`, "u").test(source),
	);
}

test("沒有登記寫入目標的發票頁，一顆寫入鍵都不准有", async () => {
	for (const [name, path] of Object.entries(INVOICE_PAGES)) {
		if (PAGE_WRITE_TARGETS[name as keyof typeof INVOICE_PAGES]) continue;
		const source = await readCode(path);
		assert.doesNotMatch(
			source,
			WRITE_CALL,
			`${name}（${path}）有寫入呼叫卻沒有登記在 PAGE_WRITE_TARGETS——` +
				"要嘛是打到不該打的端點，要嘛是登記漏了。兩種都要人看過。",
		);
	}
});

test("有寫入的發票頁，打到的端點集合逐一等於登記值", async () => {
	for (const [name, expected] of Object.entries(PAGE_WRITE_TARGETS)) {
		const path = INVOICE_PAGES[name as keyof typeof INVOICE_PAGES];
		const source = await readCode(path);

		assert.deepEqual(
			writeSegmentsIn(source),
			[...(expected ?? [])].sort(),
			`${name}（${path}）打到的發票寫入端點與登記值不符——` +
				"多出來的那一支是沒有人看過的，少掉的那一支是按鈕不見了。",
		);

		assert.doesNotMatch(
			source,
			/\bapi\.(?:post|put|patch|delete)\s*[<(]/u,
			`${name}（${path}）用了 api.post——它帶不了 Idempotency-Key，gateway 會回 400`,
		);
	}
});

test("樂觀鎖的 expectedVersion 不得是字面值", async () => {
	for (const name of Object.keys(PAGE_WRITE_TARGETS)) {
		const path = INVOICE_PAGES[name as keyof typeof INVOICE_PAGES];
		const source = await readCode(path);
		if (!/expectedVersion/u.test(source)) continue;
		assert.doesNotMatch(
			source,
			/expectedVersion:\s*(?:"[^"]*"|\d+|`[^`]*`)/u,
			`${name}（${path}）把 expectedVersion 寫成字面值——樂觀鎖失效，而且不會有任何東西轉紅`,
		);
	}
});

test("A03：七個決策的來源狀態逐列對上後端的 allowed-from", () => {
	assert.deepEqual(
		Object.fromEntries(
			Object.entries(TAX_DECISION_ALLOWED_FROM).map(([k, v]) => [
				k,
				[...v].sort(),
			]),
		),
		{
			APPROVE_INVOICE_REQUIRED: ["SELF_ISSUE_PENDING", "UNDER_REVIEW"],
			APPROVE_INVOICE_EXEMPT: ["SELF_ISSUE_PENDING", "UNDER_REVIEW"],
			REJECT: ["SELF_ISSUE_PENDING", "UNDER_REVIEW"],
			REQUEST_SUPPLEMENT: ["UNDER_REVIEW"],
			KEEP_UNDER_REVIEW: ["UNDER_REVIEW"],
			REVOKE: ["APPROVED_INVOICE_EXEMPT", "APPROVED_INVOICE_REQUIRED"],
			REOPEN_REVIEW: [
				"APPROVED_INVOICE_EXEMPT",
				"APPROVED_INVOICE_REQUIRED",
				"EXPIRED",
				"REVOKED",
			],
		},
		"與 tax_profile.go 的 taxDecisionAllowedFrom 漂移了——兩個方向都是靜默的",
	);

	assert.deepEqual(
		[...TAX_DECISION_ORDER].sort(),
		Object.keys(TAX_DECISION_ALLOWED_FROM).sort(),
		"TAX_DECISION_ORDER 沒有蓋滿 allowed-from：漏掉的那個決策永遠不會被渲染",
	);

	for (const decision of Object.keys(TAX_DECISION_ALLOWED_FROM)) {
		assert.ok(
			Object.values(SellerTaxReviewDecision).includes(
				decision as (typeof SellerTaxReviewDecision)[keyof typeof SellerTaxReviewDecision],
			),
			`${decision} 不在 CodeMeta SellerTaxReviewDecision 裡`,
		);
	}
	assert.ok(
		!("EXTEND" in TAX_DECISION_ALLOWED_FROM),
		"EXTEND 是端點 41 的稽核 reason_code，不是端點 40 的決策——放進來會多一顆打錯端點的鍵",
	);
});

test("A03：收據代製授權簽得了的狀態逐列對上端點 29 的 allowed-from", () => {
	assert.deepEqual(
		[...RECEIPT_AUTH_SIGNABLE_STATUSES].sort(),
		[
			"APPROVED_INVOICE_EXEMPT",
			"SELF_ISSUE_PENDING",
			"SUBMITTED",
			"SUPPLEMENT_REQUIRED",
			"UNDER_REVIEW",
		],
		"與 invoice-service 端點 29 的 allowed-from 漂移了——" +
			"少一個狀態 ⇒ ADM 在那個狀態下看不到授權欄，而核定的前置條件正是它",
	);
	for (const status of RECEIPT_AUTH_SIGNABLE_STATUSES) {
		assert.ok(
			Object.values(SellerTaxReviewStatus).includes(
				status as (typeof SellerTaxReviewStatus)[keyof typeof SellerTaxReviewStatus],
			),
			`${status} 不在 CodeMeta SellerTaxReviewStatus 裡`,
		);
	}
});

test("A03：未授權只擋得住「核定免用統一發票」一顆", () => {
	assert.equal(
		taxDecisionBlockedByReceiptAuth(
			SellerTaxReviewDecision.APPROVE_INVOICE_EXEMPT,
			false,
		),
		true,
		"未授權時「核定免用統一發票」必須被擋——否則 ADM 按下去才吃到 9354，而他自己解決不了",
	);
	assert.equal(
		taxDecisionBlockedByReceiptAuth(
			SellerTaxReviewDecision.APPROVE_INVOICE_EXEMPT,
			true,
		),
		false,
		"已授權還擋著 ⇒ 一個免用發票賣家都核定不了",
	);
	for (const decision of TAX_DECISION_ORDER) {
		if (decision === SellerTaxReviewDecision.APPROVE_INVOICE_EXEMPT) continue;
		for (const authorized of [true, false]) {
			assert.equal(
				taxDecisionBlockedByReceiptAuth(decision, authorized),
				false,
				`${decision} 不受 T08 拘束（後端只對 APPROVE_INVOICE_EXEMPT 回 9354）——` +
					"擋住它不會有任何東西轉紅，只是那個裁決永遠按不下去",
			);
		}
	}
});

test("A03：授權欄與 9354 分流都真的接在 code 上", async () => {
	const source = await readCode(INVOICE_PAGES.a03);

	assert.match(
		source,
		/receiptAuthRelevant\(reviewStatus\)/u,
		"授權欄的顯示條件不是 receiptAuthRelevant——" +
			"寫死成單一狀態的話，決策按鈕按得到的那幾個狀態下它不會出現",
	);
	assert.match(
		source,
		/disabled=\{[^}]*taxDecisionBlockedByReceiptAuth\(/u,
		"「核定免用統一發票」沒有接上 T08 前置條件 ⇒ ADM 按下去才會知道被擋",
	);
	assert.match(
		source,
		/code === TAX_APPROVAL_RECEIPT_AUTH_MISSING_CODE/u,
		"9354 沒有分流——前端擋住不代表它不會回來（賣家可在載入後取消授權），" +
			"沒有分流就會退化成一句沒有下一步的紅字",
	);
	assert.ok(
		!ACTION_CONFLICT_CODES.has(TAX_APPROVAL_RECEIPT_AUTH_MISSING_CODE),
		"9354 混進 ACTION_CONFLICT_CODES ⇒ 會給出一句叫人重新整理的話，" +
			"而 ADM 重整幾次都沒用，下一步是通知賣家去簽",
	);
});

test("A08：三個會轉狀態的動作只准從 ESCALATED_TO_ADM 出發", () => {
	for (const action of [
		COMPLAINT_ACTION_REQUEST_REWORK,
		COMPLAINT_ACTION_DECIDE_RESOLVED,
		COMPLAINT_ACTION_DECIDE_VIOLATION,
	]) {
		assert.deepEqual(
			COMPLAINT_ACTION_ALLOWED_FROM[action],
			["ESCALATED_TO_ADM"],
			`${action} 的來源狀態與 invoice_complaints.sql 的 CAS 述詞漂移了`,
		);
	}
	for (const action of [
		COMPLAINT_ACTION_REMIND_SELLER,
		COMPLAINT_ACTION_RECOMMEND_SUSPENSION,
	]) {
		assert.ok(
			(COMPLAINT_ACTION_ALLOWED_FROM[action] ?? []).length > 0,
			`${action} 的渲染條件是空集合——那顆鍵永遠不會出現`,
		);
	}
	assert.deepEqual(
		[...COMPLAINT_ACTION_ORDER].sort(),
		Object.keys(COMPLAINT_ACTION_ALLOWED_FROM).sort(),
		"COMPLAINT_ACTION_ORDER 沒有蓋滿 allowed-from",
	);
	for (const action of COMPLAINT_ACTION_ORDER) {
		assert.ok(COMPLAINT_ACTION_LABEL[action], `${action} 沒有顯示文字`);
		assert.ok(COMPLAINT_ACTION_CONSEQUENCE[action], `${action} 沒有後果說明`);
	}
});

test("A03：延長裁決的兩個值不是 SellerTaxReviewDecision 的成員", () => {
	assert.equal(TAX_EXTENSION_APPROVE, "APPROVE");
	assert.equal(TAX_EXTENSION_REJECT, "REJECT");
	assert.ok(
		!Object.values(SellerTaxReviewDecision).includes(
			TAX_EXTENSION_APPROVE as (typeof SellerTaxReviewDecision)[keyof typeof SellerTaxReviewDecision],
		),
		"APPROVE 撞到了 SellerTaxReviewDecision——端點 41 的值域被污染了",
	);
	assert.notEqual(
		TAX_EXTENSION_APPROVE,
		SellerTaxReviewDecision.EXTEND,
		"端點 41 送 EXTEND 會拿到 decision is outside the defined value set（100% 失敗的按鈕）",
	);
	assert.equal(TAX_EXTENSION_DEFAULT_DAYS, 30);
	assert.equal(TAX_EXTENSION_MAX_DAYS, 365);
});

test("A04 詳情頁的寫入只打 44／45／66／67 四支", async () => {
	const source = await readCode(INVOICE_PAGES.a04Detail);

	assert.match(
		source,
		/const actionPath = \(action: string\) =>/u,
		"找不到 actionPath——路徑組裝改寫了就要同步改這支測試，不是刪掉它",
	);

	const targets = [...source.matchAll(/actionPath\("([a-z_]+)"\)/gu)].map(
		(m) => m[1],
	);
	assert.deepEqual(
		[...new Set(targets)].sort(),
		["deactivations", "health_checks", "reactivations", "revocations"],
		`A04 詳情頁打到了非預期的端點：${targets.join(", ")}`,
	);

	const posts = source.match(/method:\s*"POST"/gu) ?? [];
	assert.equal(
		posts.length,
		targets.length,
		`POST 有 ${posts.length} 處但 actionPath 只有 ${targets.length} 處——有寫入沒有走 actionPath`,
	);
	assert.doesNotMatch(
		source,
		/\bapi\.(?:post|put|patch|delete)\s*[<(]/u,
		"api.post 帶不了 Idempotency-Key header，gateway 會回 400",
	);
});

test("A04：端點 44／66 帶 130 秒逾時，45／67 不帶", async () => {
	assert.equal(
		PROVIDER_SYNC_TIMEOUT_MS,
		130000,
		"同步等 AMEGO 的逾時被改了——gateway 那一側的 deadline 是 2 分鐘，前端要比它晚放棄",
	);

	const source = await readCode(INVOICE_PAGES.a04Detail);
	const SYNC_ACTIONS = new Set(["health_checks", "reactivations"]);
	const segments = source.split(/actionPath\("/u).slice(1);
	assert.equal(segments.length, 4, "actionPath 的呼叫點數量變了");

	for (const segment of segments) {
		const action = segment.slice(0, segment.indexOf('"'));
		const options = segment.slice(0, 400);
		assert.equal(
			/timeoutMs: PROVIDER_SYNC_TIMEOUT_MS/u.test(options),
			SYNC_ACTIONS.has(action),
			SYNC_ACTIONS.has(action)
				? `${action} 同步等 AMEGO 卻沒有帶 timeoutMs——每次都會在 10 秒被前端 abort`
				: `${action} 不等第三方，不該帶 130 秒逾時`,
		);
	}
});

test("api.ts 的 request() 真的會套用 timeoutMs", async () => {
	const api = await readFile("src/services/api.ts", "utf8");
	assert.match(api, /timeoutMs\?:\s*number/u, "RequestOptions 沒有 timeoutMs");
	assert.match(
		api,
		/setTimeout\(\(\) => controller\.abort\(\), timeoutMs\)/u,
		"AbortController 的逾時沒有讀 timeoutMs（還是寫死的常數）",
	);
});

test("A04：五顆 CTA 的來源狀態集合逐一對上 58A", () => {
	assert.deepEqual([...HEALTH_CHECK_HIDDEN_STATUSES].sort(), [
		"NOT_CONFIGURED",
		"NOT_STARTED",
		"REVOKED",
	]);
	assert.deepEqual([...DEACTIVATABLE_STATUSES].sort(), ["ACTIVE", "DEGRADED"]);
	assert.deepEqual([...REACTIVATABLE_STATUSES], ["SUSPENDED"]);
	assert.deepEqual([...REVOCABLE_STATUSES].sort(), [
		"ACTIVE",
		"DEGRADED",
		"SUSPENDED",
	]);
	const legal = new Set<string>(Object.values(InvoiceProviderAccountStatus));
	for (const set of [
		HEALTH_CHECK_HIDDEN_STATUSES,
		DEACTIVATABLE_STATUSES,
		REACTIVATABLE_STATUSES,
		REVOCABLE_STATUSES,
	]) {
		for (const value of set) {
			assert.ok(
				legal.has(value),
				`${value} 不是 InvoiceProviderAccountStatus 的值`,
			);
		}
	}
});

test("A04：全頁沒有顯示完整 AppKey 或憑證指紋的路徑", async () => {
	for (const path of [
		INVOICE_PAGES.a04List,
		INVOICE_PAGES.a04Detail,
		...A04_DIALOGS,
	]) {
		const source = await readCode(path);
		assert.doesNotMatch(
			source,
			/fingerprint/iu,
			`${path} 出現 fingerprint——58A 定版「本波一律不顯示」（含只印前 8 碼）`,
		);
		assert.doesNotMatch(
			source,
			/\.appKey\b/u,
			`${path} 讀了 appKey——沒有任何 RPC 回傳明文，這個欄位讀出來只會是 undefined`,
		);
	}
});

test("A08：只有「依建議建立措施」帶預填（停權、結束時間、建議理由），常駐的「建立措施」不帶；建議卡的欄標題是「建議理由」", async () => {
	const source = await readCode(INVOICE_PAGES.a08);
	assert.match(source, /<Field label="建議理由" full>/u);
	assert.doesNotMatch(source, /可直接複製到措施的理由/u);
	assert.equal(source.match(/measureInitialFromSuggestion\(/gu)?.length, 1);
	const targets = callArguments(source, "setMeasureTarget").filter(
		(argument) => argument !== "null",
	);
	assert.deepEqual(
		targets.toSorted(),
		[
			"{ storeId: complaint.storeId }",
			"{ storeId: recommendation.storeId || complaint.storeId, initial: measureInitialFromSuggestion(recommendation, new Date()) }",
		]
			.map(squash)
			.toSorted(),
	);
	assert.match(source, /initial=\{measureTarget\.initial\}/u);
});

test("A08：措施只經建立措施對話框的 CreateMeasure 建立，不呼叫發票模組或舊的停權端點", async () => {
	const source = await readCode(INVOICE_PAGES.a08);
	assert.doesNotMatch(source, /api\/v1\/admin\/violations/u);
	assert.doesNotMatch(source, /suspensions/u);
	assert.doesNotMatch(source, /\/admin\/violations/u);
	const governanceMethods = new Set(
		[...source.matchAll(/SellerGovernanceAdminService\.method\.(\w+)/gu)].map(
			(m) => m[1],
		),
	);
	assert.deepEqual([...governanceMethods], ["createMeasure"]);
	assert.equal(
		source.match(/createMeasureMutation\.mutateAsync\(/gu)?.length,
		1,
		"CreateMeasure 只能有一個送出點",
	);
	assert.match(
		source,
		/const handleCreateMeasure = async \([^)]*\) => \{\s*await createMeasureMutation\.mutateAsync\(request\)/u,
	);
	assert.equal(source.match(/handleCreateMeasure/gu)?.length, 2);
	assert.match(source, /onConfirm=\{handleCreateMeasure\}/u);
	assert.match(
		source,
		/from "@\/app\/admin\/merchants\/\[id\]\/CreateMeasureDialog"/u,
	);
	assert.doesNotMatch(source, /invoice_not_issued/u);
});

const SIDEBAR_EXEMPT_ROUTES = ["/admin/invoices/issuances/new"];

async function invoiceStaticRoutes(): Promise<string[]> {
	const roots = await readdir("src/app/admin/invoices", {
		withFileTypes: true,
		recursive: true,
	});
	return roots
		.filter((e) => e.isFile() && e.name === "page.tsx")
		.map((e) =>
			(e.parentPath ?? "").replace(/^src\/app/u, "").replaceAll("\\", "/"),
		)
		.filter((route) => !route.includes("["));
}

test("每個非動態的發票頁都登記在 Sidebar（豁免清單除外）", async () => {
	const sidebar = await readFile("src/components/Layout/Sidebar.tsx", "utf8");
	const routes = await invoiceStaticRoutes();

	assert.ok(routes.length >= 5, `掃到的發票路由太少：${routes.join(", ")}`);
	for (const exempt of SIDEBAR_EXEMPT_ROUTES) {
		assert.ok(
			routes.includes(exempt),
			`${exempt} 在豁免清單裡但頁面不存在——過期的豁免要刪掉`,
		);
	}
	for (const route of routes) {
		if (SIDEBAR_EXEMPT_ROUTES.includes(route)) continue;
		assert.match(
			sidebar,
			new RegExp(`href:\\s*"${route}"`, "u"),
			`${route} 沒有登記進 Sidebar 的 navGroups`,
		);
	}
});

test("Sidebar 豁免的發票頁仍然有入口（不得只靠直接輸入網址）", async () => {
	const sources: string[] = [];
	for (const root of ["src/app/admin/invoices", "src/features/invoices"]) {
		const entries = await readdir(root, {
			withFileTypes: true,
			recursive: true,
		}).catch(() => []);
		for (const entry of entries) {
			if (!entry.isFile() || !/\.tsx?$/u.test(entry.name)) continue;
			const path = `${entry.parentPath ?? root}/${entry.name}`;
			sources.push(await readCode(path));
		}
	}
	for (const exempt of SIDEBAR_EXEMPT_ROUTES) {
		assert.ok(
			sources.some((source) => source.includes(`"${exempt}"`)),
			`${exempt} 沒有任何發票頁連得過去 ⇒ 它沒有入口`,
		);
	}
});

import {
	auditActionGroupOf,
	auditActionOptionGroups,
	auditChangeSummary,
} from "../src/features/invoices/audit-logs";
import {
	DOCUMENT_STATUS_BADGE_VARIANT,
	FULFILLMENT_MODE_BADGE_VARIANT,
} from "../src/features/invoices/badge-variants";
import {
	checkDateRange,
	isWireDate,
} from "../src/features/invoices/date-range";
import {
	documentTimelineLabel,
	fileUnavailableText,
} from "../src/features/invoices/documents";
import {
	INVOICE_DOCUMENT_STATUS_LABEL,
	INVOICE_OPERATION_TYPE_LABEL,
	InvoiceDocumentStatus,
	InvoiceFulfillmentMode,
} from "../src/lib/codemeta";

const WAVE3_PAGES = {
	a10: "src/app/admin/invoices/audit-logs/page.tsx",
	a10Console: "src/features/invoices/components/InvoiceAuditConsole.tsx",
	a10Dialog: "src/features/invoices/components/InvoiceAuditDetailDialog.tsx",
	a12: "src/app/admin/invoices/documents/page.tsx",
	a13: "src/app/admin/invoices/documents/[documentId]/page.tsx",
} as const;

test("A12：文件狀態顏色表 ＝ CodeMeta 的 11 值（VOIDING 與 RESOLVED_EXTERNALLY 不得漏）", () => {
	assert.deepEqual(
		Object.keys(DOCUMENT_STATUS_BADGE_VARIANT).sort(),
		Object.values(InvoiceDocumentStatus).sort(),
	);
	assert.equal(DOCUMENT_STATUS_BADGE_VARIANT.VOIDING, "info");
	assert.equal(DOCUMENT_STATUS_BADGE_VARIANT.RESOLVED_EXTERNALLY, "success");
	for (const ghost of [
		"SELF_ISSUED_REPORTED",
		"DELEGATED_TO_ISSUER",
		"CANCELLED",
	]) {
		assert.equal(DOCUMENT_STATUS_BADGE_VARIANT[ghost], undefined);
	}
	assert.equal(
		DOCUMENT_STATUS_BADGE_VARIANT.__A_VALUE_THE_FRONTEND_DOES_NOT_KNOW__,
		undefined,
	);
});

test("A12：開票模式顏色表 ＝ CodeMeta 的 4 值，LEGACY_MANUAL 不得是 danger", () => {
	assert.deepEqual(
		Object.keys(FULFILLMENT_MODE_BADGE_VARIANT).sort(),
		Object.values(InvoiceFulfillmentMode).sort(),
	);
	assert.notEqual(FULFILLMENT_MODE_BADGE_VARIANT.LEGACY_MANUAL, "danger");
});

test("A13：timeline 的中文查文件狀態表（契約給的是 to_status，不是 timeline event）", () => {
	assert.equal(
		documentTimelineLabel("AWAITING_MANUAL"),
		INVOICE_DOCUMENT_STATUS_LABEL.AWAITING_MANUAL,
	);
	assert.equal(documentTimelineLabel("VOIDING"), "作廢中");
	assert.equal(typeof documentTimelineLabel("ALLOWANCE_APPLIED"), "string");
	assert.equal(
		documentTimelineLabel("A_STATUS_THE_FRONTEND_DOES_NOT_KNOW"),
		"A_STATUS_THE_FRONTEND_DOES_NOT_KNOW",
	);
	assert.equal(documentTimelineLabel(""), "—");
});

test("A12：fileUnavailableReason 不寫死中文對照（那個值域沒有 SSOT）", () => {
	assert.ok(fileUnavailableText("CARRIER_NOT_WON").includes("CARRIER_NOT_WON"));
	assert.equal(fileUnavailableText(""), "沒有可下載的檔案");
});

test("A10：變更摘要沒有 PENDING 分支，且『未寫入』與『無欄位差異』不共用一句", () => {
	assert.equal(auditChangeSummary("FAILED", "", ""), "未寫入");
	assert.equal(auditChangeSummary("FAILED", '{"a":1}', '{"a":2}'), "未寫入");
	assert.equal(auditChangeSummary("SUCCESS", "", ""), "無欄位差異");
	assert.notEqual(
		auditChangeSummary("SUCCESS", '{"a":1}', '{"a":2}'),
		"無欄位差異",
	);
	assert.doesNotMatch(auditChangeSummary("PENDING", "", ""), /結果未確認/u);
});

test("A10：全頁沒有保留天數那一列（端點 61 沒有 retention 欄位）", async () => {
	for (const path of [
		WAVE3_PAGES.a10,
		WAVE3_PAGES.a10Console,
		WAVE3_PAGES.a10Dialog,
	]) {
		const source = await readCode(path);
		assert.doesNotMatch(source, /保留/u, `${path} 出現了保留天數相關文字`);
		assert.doesNotMatch(source, /adm-audit-retention/u);
	}
});

test("A10：操作類型下拉分組涵蓋 CodeMeta 的六個值，且沒有空組", () => {
	const groups = auditActionOptionGroups();
	const flattened = groups.flatMap(([, options]) => options.map(([v]) => v));
	assert.deepEqual(
		flattened.sort(),
		Object.keys(INVOICE_OPERATION_TYPE_LABEL).sort(),
		"分組漏掉／重複某個值 ⇒ 那個操作類型在下拉裡消失或出現兩次",
	);
	for (const [, options] of groups) assert.ok(options.length > 0);
	assert.equal(auditActionGroupOf("VOID_ALLOWANCE"), "void");
	assert.equal(auditActionGroupOf("ALLOWANCE"), "allowance");
	assert.equal(auditActionGroupOf("SOMETHING_NEW_FROM_BACKEND"), "other");
});

test("端點 47／61 的日期是 YYYY-MM-DD，且 from > to 前端就擋（後端不會報錯）", () => {
	assert.ok(isWireDate("2026-08-30"));
	assert.equal(isWireDate("2026-08-30T14:00"), false);
	assert.equal(isWireDate("2026/08/30"), false);

	assert.equal(checkDateRange("", "").ok, true);
	assert.equal(checkDateRange("2026-08-01", "2026-08-30").ok, true);
	assert.equal(checkDateRange("2026-08-30", "2026-08-30").ok, true);
	const reversed = checkDateRange("2026-08-30", "2026-08-01");
	assert.equal(reversed.ok, false);
	assert.match(reversed.message, /不能晚於/u);
	assert.equal(checkDateRange("2026-08-30T14:00", "").ok, false);
});

test('A10／A12 的日期輸入是 type="date" 不是 datetime-local', async () => {
	for (const path of [WAVE3_PAGES.a10Console, WAVE3_PAGES.a12]) {
		const source = await readCode(path);
		assert.doesNotMatch(
			source,
			/datetime-local/u,
			`${path} 用了 datetime-local`,
		);
		assert.match(source, /type="date"/u, `${path} 沒有日期輸入`);
	}
});

test("A10／A12 一律唯讀；A13 的寫入只有登記過的那兩條", async () => {
	for (const [name, path] of Object.entries(WAVE3_PAGES)) {
		const source = await readCode(path);
		for (const verb of ["post", "put", "patch", "delete"]) {
			assert.doesNotMatch(
				source,
				new RegExp(`api\\.${verb}\\s*[<(]`, "u"),
				`${name}（${path}）呼叫了 api.${verb}`,
			);
		}
	}
	const a10 = await readCode(WAVE3_PAGES.a10);
	const a12 = await readCode(WAVE3_PAGES.a12);
	for (const [name, source] of [
		["A10", a10],
		["A12", a12],
	] as const) {
		assert.ok(
			!/method:\s*"(POST|PUT|PATCH|DELETE)"/u.test(source),
			`${name} 出現了寫入呼叫，但它依 58A 是唯讀頁`,
		);
	}
	const a13 = await readCode(WAVE3_PAGES.a13);
	const writes = [...a13.matchAll(/method:\s*"POST"/gu)].length;
	assert.equal(
		writes,
		2,
		`A13 的 POST 呼叫應恰好 2 條（端點 49 重寄通知、端點 73 送回自動線），實得 ${writes} 條`,
	);
	assert.match(a13, /notification_resends/u, "A13 少了端點 49");
	assert.match(a13, /manual_resolutions/u, "A13 少了端點 73");
});

test("A13 不畫作廢／折讓／重開／編輯，連 disabled 的都沒有", async () => {
	const source = await readCode(WAVE3_PAGES.a13);
	for (const word of ["作廢這張", "開立折讓", "重新開立", "編輯發票"]) {
		assert.ok(!source.includes(word), `A13 出現了 ${word}`);
	}
	assert.match(source, /查看工作/u, "A13 → A06 的雙向連結不得消失");
});

test("A12／A13 不自行拼接 PDF 下載路徑（陷阱 T22）", async () => {
	for (const path of [WAVE3_PAGES.a12, WAVE3_PAGES.a13]) {
		const source = await readCode(path);
		assert.doesNotMatch(source, /file\/content/u, `${path} 拼接了下載路徑`);
		assert.doesNotMatch(source, /invoiceFileKey/u, `${path} 顯示了 objectKey`);
	}
});

test("A12 不做金額加總、不做輪詢", async () => {
	const source = await readCode(WAVE3_PAGES.a12);
	assert.doesNotMatch(source, /總計|合計/u);
	assert.doesNotMatch(source, /refetchInterval\s*:/u);
	assert.doesNotMatch(source, /setInterval\(/u);
});

test("A10 不做輪詢，也不畫匯出鍵", async () => {
	const source = await readCode(WAVE3_PAGES.a10Console);
	assert.doesNotMatch(source, /refetchInterval\s*:/u);
	assert.doesNotMatch(source, /setInterval\(/u);
	assert.doesNotMatch(source, /匯出|下載/u);
});

test("A12／A13 不得出現契約上不存在的欄名（渲染 undefined 沒有東西會轉紅）", async () => {
	const a12 = await readCode(WAVE3_PAGES.a12);
	for (const field of ["storeName"]) {
		assert.doesNotMatch(
			a12,
			new RegExp(`\\.${field}\\b`, "u"),
			`A12 讀了 ${field}`,
		);
	}
	const a13 = await readCode(WAVE3_PAGES.a13);
	for (const field of [
		"fulfillmentMode",
		"downloadPath",
		"idempotencyKey",
		"createdBy",
	]) {
		assert.doesNotMatch(
			a13,
			new RegExp(`\\.${field}\\b`, "u"),
			`A13 讀了 ${field}`,
		);
	}
});

test("A12／A13 顯示完整發票號碼，且不得自己補遮罩", async () => {
	for (const path of [WAVE3_PAGES.a12, WAVE3_PAGES.a13]) {
		const source = await readCode(path);
		assert.match(source, /invoiceNumber/u, `${path} 沒有顯示發票號碼`);
		assert.doesNotMatch(source, /invoiceNoMasked/u);
		assert.doesNotMatch(source, /\*\*\*\*/u, `${path} 自己加了遮罩`);
	}
});

test("A13 副標宣告存取留痕，而 A06 不得宣告（陷阱 T30）", async () => {
	const a13 = await readCode(WAVE3_PAGES.a13);
	assert.match(a13, /記錄一筆存取紀錄/u);
	const a06 = await readCode("src/app/admin/invoices/jobs/[jobId]/page.tsx");
	assert.doesNotMatch(a06, /記錄一筆存取紀錄/u);
});

test("A13 的 ?from=duplicate 是 info 不是 error", async () => {
	const source = await readCode(WAVE3_PAGES.a13);
	assert.match(source, /from=== "duplicate"|from"\) === "duplicate"/u);
	const banner = source.slice(source.indexOf("fromDuplicate ?"));
	assert.match(banner.slice(0, 400), /role="status"/u);
	assert.doesNotMatch(banner.slice(0, 400), /role="alert"/u);
});

test("A10／A12 的表格有 sr-only caption，且 .sr-only 真的有宣告", async () => {
	for (const path of [WAVE3_PAGES.a10Console, WAVE3_PAGES.a12]) {
		const source = await readCode(path);
		assert.match(
			source,
			/<caption className="sr-only">/u,
			`${path} 缺 caption`,
		);
		assert.match(source, /scope="col"/u, `${path} 的 th 缺 scope`);
	}
	const css = await readFile("src/styles/pages/Invoice.css", "utf8");
	assert.match(css, /^\.sr-only \{/mu, "Invoice.css 沒有宣告 .sr-only");
});

test("發票頁用到 DelegatedOperations.css 專有的 class 時必須 import 它", async () => {
	const classesIn = async (file: string) => {
		const css = await readFile(file, "utf8");
		return new Set([...css.matchAll(/\.(adm-[a-z0-9-]+)/gu)].map((m) => m[1]));
	};
	const delegated = await classesIn("src/styles/pages/DelegatedOperations.css");
	const invoice = await classesIn("src/styles/pages/Invoice.css");
	const exclusive = new Set([...delegated].filter((c) => !invoice.has(c)));
	assert.ok(
		exclusive.has("adm-operation-boundary"),
		"DelegatedOperations.css 不再宣告 adm-operation-boundary——樣式搬家了就要同步改這支測試",
	);

	const entries = await readdir("src/app/admin/invoices", {
		withFileTypes: true,
		recursive: true,
	});
	const pages = entries
		.filter((e) => e.isFile() && e.name === "page.tsx")
		.map((e) => `${e.parentPath}/page.tsx`);
	assert.ok(pages.length >= 5, "掃到的發票頁太少");

	for (const page of pages) {
		const dir = page.slice(0, page.lastIndexOf("/"));
		const source = await readFile(page, "utf8");
		const bundle = [source];
		for (const m of source.matchAll(/from\s+"(\.\/[^"]+)"/gu)) {
			bundle.push(
				await readFile(`${dir}/${m[1].slice(2)}.tsx`, "utf8").catch(() => ""),
			);
		}
		const used = new Set<string>();
		for (const text of bundle) {
			for (const m of text.matchAll(/className="([^"]*)"/gu)) {
				for (const cls of m[1].split(/\s+/u))
					if (exclusive.has(cls)) used.add(cls);
			}
		}
		if (used.size === 0) continue;
		assert.ok(
			source.includes('import "@/styles/pages/DelegatedOperations.css"'),
			`${page} 用了 ${[...used].join("／")}（只有 DelegatedOperations.css 有）卻沒有 import 它` +
				"——畫面會變成零樣式，而且不會有任何東西轉紅",
		);
	}
});

test("A10 的明細 dialog 用共用 Dialog（portal 是 Dialog 唯一的行為，表格內開 modal 不會被困住）", async () => {
	const source = await readCode(WAVE3_PAGES.a10Dialog);
	assert.match(source, /<Dialog\b/u);
	assert.doesNotMatch(source, /<Dialog\b[^>]*\bportal\b/u);
	assert.match(
		source,
		/import \{[^}]*\bDialog\b[^}]*\} from "@\/components\/UI"/u,
	);
});

function normaliseInterpolations(source: string): string {
	// biome-ignore lint/suspicious/noTemplateCurlyInString: 見上一行
	return source.replace(/\$\{[^{}]*\}/gu, "${X}");
}

test("發票模組內所有指向 /admin/invoices 的連結都有對應的頁面", async () => {
	const roots = ["src/app/admin/invoices", "src/features/invoices"];
	const sources: string[] = [];
	for (const root of roots) {
		const entries = await readdir(root, {
			withFileTypes: true,
			recursive: true,
		}).catch(() => []);
		for (const entry of entries) {
			if (!entry.isFile() || !entry.name.endsWith(".ts")) {
				if (!entry.isFile() || !entry.name.endsWith(".tsx")) continue;
			}
			sources.push(
				normaliseInterpolations(
					await readCode(`${entry.parentPath ?? root}/${entry.name}`),
				),
			);
		}
	}
	assert.ok(sources.length > 0, "一個發票檔案都沒掃到");

	const pageEntries = await readdir("src/app/admin/invoices", {
		withFileTypes: true,
		recursive: true,
	});
	const existing = new Set(
		pageEntries
			.filter((e) => e.isFile() && e.name === "page.tsx")
			.map((e) =>
				(e.parentPath ?? "")
					.replaceAll("\\", "/")
					.replace(/^src\/app/u, "")
					.split("/")
					.map((seg) => (seg.startsWith("[") ? "[x]" : seg))
					.join("/"),
			),
	);
	assert.ok(
		existing.size >= 5,
		`掃到的發票路由太少：${[...existing].join(", ")}`,
	);

	const LINK = /(?<!\/api\/v1)\/admin\/invoices(?:\/[^"'`\s?)]*)?/gu;
	const missing = new Set<string>();
	for (const source of sources) {
		for (const raw of source.match(LINK) ?? []) {
			if (raw.includes("_") || /(?<!\$)\{/u.test(raw)) continue;
			const normalised = raw
				.split("?")[0]
				.replace(/\/$/u, "")
				.split("/")
				.map((seg) =>
					seg.startsWith("${") ? "[x]" : seg.replace(/\$\{[^}]*\}$/u, ""),
				)
				.join("/");
			if (!existing.has(normalised)) missing.add(raw);
		}
	}
	assert.deepEqual(
		[...missing].sort(),
		[],
		"這些連結沒有對應的 page.tsx ⇒ 按下去是 404，而 ADM 沒有任何 gate 會告訴你",
	);
});

test("A12：不讀取已從 invoice 契約移除的出貨狀態", async () => {
	const a12 = await readCode(WAVE3_PAGES.a12);
	assert.doesNotMatch(
		a12,
		new RegExp(`${["shipment", "Status"].join("")}`, "u"),
		"發票列表不得讀取或顯示不再由 invoice 契約提供的狀態",
	);
});
