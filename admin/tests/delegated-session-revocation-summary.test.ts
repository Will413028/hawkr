import assert from "node:assert/strict";
import { createRequire } from "node:module";
import test from "node:test";
import { sessionRevokedByText } from "../src/features/delegated-operations/format";
import { parseDelegatedSessionReport } from "../src/features/delegated-operations/governance";

const SESSION_ID = "7494008076136087552";

const SESSION_SUMMARY = {
	sessionId: SESSION_ID,
	displayCode: "OPS-1KXP05J5SRQPS",
	target: {
		storeId: "2685914682",
		sellerAccountId: "2685914682",
		storeName: "梨山盛花園",
	},
	actor: { adminId: "2661027599", displayName: "alexischen" },
	issuedAt: "2026-08-14T12:32:37Z",
	endedAt: null,
	durationSeconds: "327",
	status: "active",
	operationCount: "2",
	riskOperationCount: "0",
	pendingAuditCount: "0",
	session: {
		reason: { code: "seller_request", label: "賣家請求" },
		caseReference: "CS-20260814-001",
	},
	fulfillmentActionCount: "0",
	financeActionCount: "0",
	auditRetentionDays: "730",
	revokedAt: null,
	revokedByAdminId: null,
	revokedByAdminDisplayName: null,
	revokeReason: null,
};

const REVOKED_AT = "2026-08-14T12:39:29Z";
const REVOKE_REASON = "賣家來電表示已自行處理，提前中止本次代行。";

const REVOKED_SUMMARY = {
	...SESSION_SUMMARY,
	status: "revoked",
	endedAt: REVOKED_AT,
	revokedAt: REVOKED_AT,
	revokedByAdminId: "2661027599",
	revokedByAdminDisplayName: "ops-admin@example.com",
	revokeReason: REVOKE_REASON,
};

test("① 摘要 parser 收下撤銷四件套", () => {
	const parsed = parseDelegatedSessionReport(REVOKED_SUMMARY);
	assert.ok(parsed);
	assert.equal(parsed.revokedAt, REVOKED_AT);
	assert.equal(parsed.revokedByAdminId, "2661027599");
	assert.equal(parsed.revokedByAdminDisplayName, "ops-admin@example.com");
	assert.equal(parsed.revokeReason, REVOKE_REASON);
});

test("未撤銷時四欄是 null，不是 undefined 或空字串", () => {
	const parsed = parseDelegatedSessionReport(SESSION_SUMMARY);
	assert.ok(parsed);
	assert.equal(parsed.revokedAt, null);
	assert.equal(parsed.revokedByAdminId, null);
	assert.equal(parsed.revokedByAdminDisplayName, null);
	assert.equal(parsed.revokeReason, null);
});

test("缺欄視同沒有；型別錯仍整份 fail closed", () => {
	const withoutRevocation = { ...SESSION_SUMMARY } as Record<string, unknown>;
	for (const key of [
		"revokedAt",
		"revokedByAdminId",
		"revokedByAdminDisplayName",
		"revokeReason",
	]) {
		delete withoutRevocation[key];
	}
	const parsed = parseDelegatedSessionReport(withoutRevocation);
	assert.ok(parsed, "缺欄不該讓整份摘要作廢");
	assert.equal(parsed.revokedAt, null);
	assert.equal(parsed.revokeReason, null);

	for (const broken of [
		{ ...REVOKED_SUMMARY, revokedAt: "2026-08-14T20:39:29+08:00" },
		{ ...REVOKED_SUMMARY, revokedAt: 1_755_175_169 },
		{ ...REVOKED_SUMMARY, revokedByAdminId: 2_661_027_599 },
		{ ...REVOKED_SUMMARY, revokedByAdminDisplayName: { email: "x@y.z" } },
		{ ...REVOKED_SUMMARY, revokeReason: "超".repeat(201) },
		{ ...REVOKED_SUMMARY, revokeReason: "含控制字元\u0007" },
	]) {
		assert.equal(
			parseDelegatedSessionReport(broken),
			null,
			`should fail closed: ${JSON.stringify(broken.revokedAt)}／${JSON.stringify(
				broken.revokedByAdminId,
			)}`,
		);
	}
});

test("摘要 parser 是冪等的：BFF 與瀏覽器會各解析一次同一份資料", () => {
	const first = parseDelegatedSessionReport(REVOKED_SUMMARY);
	assert.ok(first);
	const second = parseDelegatedSessionReport(first);
	assert.deepEqual(second, first);
});

test("撤銷者那一行：全形括號結尾不再補半形空格", () => {
	const line = sessionRevokedByText(
		REVOKED_AT,
		"ops-admin@example.com",
		"2661027599",
	);
	assert.match(line, /由 ops-admin@example\.com（2661027599）撤銷$/u);
	assert.doesNotMatch(line, /）\s撤銷/u);
});

test("撤銷者缺席時說得出缺了什麼，不是省略整句", () => {
	assert.match(
		sessionRevokedByText(REVOKED_AT, null, "2661027599"),
		/由 管理員（2661027599）撤銷$/u,
	);
	assert.match(
		sessionRevokedByText(REVOKED_AT, "ops-admin@example.com", null),
		/由 ops-admin@example\.com 撤銷$/u,
	);
	assert.match(
		sessionRevokedByText(REVOKED_AT, null, null),
		/由 未記錄操作者撤銷$/u,
	);
});

const requireFromTest = createRequire(__filename);
requireFromTest.extensions[".css"] = () => {};

interface ReactLike {
	createElement: (
		type: unknown,
		props?: unknown,
		...children: unknown[]
	) => unknown;
}

const { createElement } = requireFromTest("react") as ReactLike;
const { renderToStaticMarkup } = requireFromTest("react-dom/server") as {
	renderToStaticMarkup: (element: unknown) => string;
};
const { QueryClient, QueryClientProvider } = requireFromTest(
	"@tanstack/react-query",
) as {
	QueryClient: new (
		options?: unknown,
	) => {
		prefetchQuery: (options: unknown) => Promise<void>;
	};
	QueryClientProvider: unknown;
};
const { AppRouterContext } = requireFromTest(
	"next/dist/shared/lib/app-router-context.shared-runtime",
) as { AppRouterContext: { Provider: unknown } };

const SessionAuditConsole = requireFromTest(
	"../src/features/delegated-operations/components/SessionAuditConsole",
).default as unknown;
const { getDelegatedSessionReport } = requireFromTest(
	"../src/services/delegated-operations",
) as {
	getDelegatedSessionReport: (sessionId: string) => Promise<unknown>;
};

const ROUTER_STUB = {
	push: () => {},
	replace: () => {},
	refresh: () => {},
	back: () => {},
	forward: () => {},
	prefetch: () => {},
};

async function seedSummary(summary: unknown): Promise<unknown> {
	const original = globalThis.fetch;
	globalThis.fetch = (async () =>
		new Response(JSON.stringify({ code: 0, data: summary }), {
			status: 200,
			headers: { "content-type": "application/json" },
		})) as typeof fetch;
	try {
		const client = new QueryClient({
			defaultOptions: { queries: { retry: false, retryOnMount: false } },
		});
		await client.prefetchQuery({
			queryKey: ["delegated-governance", SESSION_ID, "summary"],
			queryFn: () => getDelegatedSessionReport(SESSION_ID),
		});
		return client;
	} finally {
		globalThis.fetch = original;
	}
}

function renderConsole(client: unknown): string {
	return renderToStaticMarkup(
		createElement(
			AppRouterContext.Provider,
			{ value: ROUTER_STUB },
			createElement(
				QueryClientProvider,
				{ client },
				createElement(SessionAuditConsole, { sessionId: SESSION_ID }),
			),
		),
	);
}

test("② 已撤銷的工作階段：畫面上讀得到誰撤的、什麼時候、為什麼", async () => {
	const html = renderConsole(await seedSummary(REVOKED_SUMMARY));

	assert.match(
		html,
		new RegExp(REVOKE_REASON, "u"),
		`撤銷理由沒有渲染出來：${html.slice(0, 1200)}`,
	);
	assert.match(html, /ops-admin@example\.com/u);
	assert.match(html, /2661027599/u);
	assert.match(html, /2026\/08\/14 20:39:29/u);
	assert.match(html, /撤銷紀錄/u);
	assert.match(html, /adm-audit-revocation/u);
});

test("③ 未撤銷的工作階段不得多出一塊空白區", async () => {
	const html = renderConsole(await seedSummary(SESSION_SUMMARY));

	assert.match(html, /工作階段摘要/u);
	assert.match(html, /OPS-1KXP05J5SRQPS/u);

	assert.doesNotMatch(html, /adm-audit-revocation/u);
	assert.doesNotMatch(html, /撤銷紀錄/u);
	assert.doesNotMatch(html, /未記錄撤銷理由|未記錄操作者/u);
});

test("gateway 尚未下發四欄時整塊不渲染，不得宣稱「未記錄」", async () => {
	const legacy = { ...REVOKED_SUMMARY } as Record<string, unknown>;
	for (const key of [
		"revokedAt",
		"revokedByAdminId",
		"revokedByAdminDisplayName",
		"revokeReason",
	]) {
		delete legacy[key];
	}
	const html = renderConsole(await seedSummary(legacy));

	assert.match(html, /工作階段摘要/u);
	assert.match(html, /已撤銷/u);
	assert.doesNotMatch(html, /adm-audit-revocation/u);
	assert.doesNotMatch(html, /未記錄撤銷理由/u);
});
