import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { createRequire } from "node:module";
import test from "node:test";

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
	QueryClient: new (options?: unknown) => unknown;
	QueryClientProvider: unknown;
};
const { SearchParamsContext } = requireFromTest(
	"next/dist/shared/lib/hooks-client-context.shared-runtime",
) as { SearchParamsContext: { Provider: unknown } };

const MerchantOperationEntry = requireFromTest(
	"../src/features/delegated-operations/components/MerchantOperationEntry",
).default as unknown;
const OperationPreflightDialog = requireFromTest(
	"../src/features/delegated-operations/components/OperationPreflightDialog",
).default as unknown;

function renderEntry(
	props: Record<string, unknown>,
	search = "",
	client: unknown = new QueryClient({
		defaultOptions: { queries: { retry: false } },
	}),
): string {
	return renderToStaticMarkup(
		createElement(
			SearchParamsContext.Provider,
			{ value: new URLSearchParams(search) },
			createElement(
				QueryClientProvider,
				{ client },
				createElement(MerchantOperationEntry, props),
			),
		),
	);
}

const STORE_ID = "2685914682";

const { DelegatedOperationClientError } = requireFromTest(
	"../src/services/delegated-operations",
) as {
	DelegatedOperationClientError: new (
		message: string,
		status: number,
		code?: number | string,
		traceId?: string,
		deniedCode?: number,
	) => Error;
};

async function seedPreflight(result: {
	resolve?: unknown;
	reject?: unknown;
}): Promise<unknown> {
	const client = new QueryClient({
		defaultOptions: { queries: { retry: false, retryOnMount: false } },
	}) as {
		prefetchQuery: (options: unknown) => Promise<void>;
	};
	await client.prefetchQuery({
		queryKey: ["delegated-operation", "preflight", STORE_ID],
		queryFn: () =>
			"reject" in result
				? Promise.reject(result.reject)
				: Promise.resolve(result.resolve),
		retry: false,
	});
	return client;
}

const ALLOWED_PREFLIGHT = {
	allowed: true,
	target: {
		storeId: STORE_ID,
		sellerAccountId: STORE_ID,
		storeName: "陳記",
	},
	actor: { adminId: "2661027599", displayName: "alexischen" },
	reasonOptions: [
		{ code: "seller_request", label: "賣家請求", caseReferenceRequired: false },
	],
	capabilities: ["storefront.read"],
	ttlSeconds: 600,
	idleSeconds: 900,
	caseReferenceRequired: false,
};

test("① 操作者無 session-create capability：入口整個不渲染，且原因不得把它救回來", () => {
	assert.equal(renderEntry({ storeId: "2685914682", enabled: false }), "");

	assert.equal(
		renderEntry({
			storeId: "2685914682",
			enabled: false,
			blockedReason: "帳號停權中，無法代行。",
		}),
		"",
	);
});

test("② 目標店家不合格：按鈕仍在原位，disabled，且 label 就是原因", () => {
	const html = renderEntry({
		storeId: "2685914682",
		enabled: true,
		blockedReason: "帳號停權中，無法代行。",
		label: "代行營運",
		compact: true,
	});

	const button = html.match(/<button[^>]*>([\s\S]*?)<\/button>/u);
	assert.ok(button, `不合格的列沒有渲染任何按鈕（操作欄空白）：${html}`);
	assert.match(
		button[0],
		/\sdisabled\b/u,
		`按鈕沒有 disabled ⇒ 不可代行的店家看起來可以按：${button[0]}`,
	);
	assert.equal(button[1].trim(), "帳號停權中，無法代行。");
	assert.doesNotMatch(button[0], /代行營運/u);

	assert.doesNotMatch(button[0], /aria-haspopup/u);
	assert.doesNotMatch(button[0], /aria-expanded/u);
});

test("② 合格的列不受影響：仍是可按的入口，會開對話框", () => {
	const html = renderEntry({
		storeId: "2685914682",
		enabled: true,
		label: "代行營運",
		compact: true,
	});
	assert.match(html, /aria-haspopup="dialog"/u);
	assert.doesNotMatch(html, /\sdisabled\b/u);
	assert.match(html, /代行營運/u);
});

test("③ preflight 拒絕：按鈕停用，label 就是伺服器下發的原因", async () => {
	const client = await seedPreflight({
		reject: new DelegatedOperationClientError(
			"店家等待刪除，無法代行。",
			403,
			"DELEGATED_OPERATION_DENIED",
			undefined,
			9272,
		),
	});
	const html = renderEntry(
		{ storeId: STORE_ID, enabled: true, resolveEligibility: true },
		"",
		client,
	);

	const button = html.match(/<button[^>]*>([\s\S]*?)<\/button>/u);
	assert.ok(button, `沒有渲染任何按鈕：${html}`);
	assert.match(
		button[0],
		/\sdisabled\b/u,
		`preflight 已經說不行，按鈕卻還可以按：${button[0]}`,
	);
	assert.equal(button[1].trim(), "店家等待刪除，無法代行。");
	assert.doesNotMatch(button[0], /aria-haspopup/u);
});

test("③ preflight 還在問：停用並說正在確認，不先給可按的入口再抽掉", () => {
	const html = renderEntry({
		storeId: STORE_ID,
		enabled: true,
		resolveEligibility: true,
	});
	const button = html.match(/<button[^>]*>([\s\S]*?)<\/button>/u);
	assert.ok(button, `沒有渲染任何按鈕：${html}`);
	assert.match(button[0], /\sdisabled\b/u);
	assert.equal(button[1].trim(), "確認代行資格中…");
});

test("③ preflight 通過：仍是可按的入口", async () => {
	const client = await seedPreflight({ resolve: ALLOWED_PREFLIGHT });
	const html = renderEntry(
		{ storeId: STORE_ID, enabled: true, resolveEligibility: true },
		"",
		client,
	);
	assert.match(html, /aria-haspopup="dialog"/u);
	assert.doesNotMatch(html, /\sdisabled\b/u);
});

test("③ preflight 問不到（非 403）：入口保持可按，讓對話框顯示錯誤與重試", async () => {
	const client = await seedPreflight({
		reject: new DelegatedOperationClientError(
			"無法連線至代行營運服務",
			502,
			"UPSTREAM_UNREACHABLE",
		),
	});
	const html = renderEntry(
		{ storeId: STORE_ID, enabled: true, resolveEligibility: true },
		"",
		client,
	);
	assert.match(html, /aria-haspopup="dialog"/u);
	assert.doesNotMatch(html, /\sdisabled\b/u);
});

test("③ 權限閘門仍在最前面：enabled=false 時 resolveEligibility 救不回入口", async () => {
	const client = await seedPreflight({ resolve: ALLOWED_PREFLIGHT });
	assert.equal(
		renderEntry(
			{ storeId: STORE_ID, enabled: false, resolveEligibility: true },
			"",
			client,
		),
		"",
	);
});

test("賣家列把入口永遠掛上去，原因只來自伺服器給的 delegationUnavailabilities，client 沒有本地判準", async () => {
	const page = await readFile("src/app/admin/merchants/page.tsx", "utf8");

	assert.doesNotMatch(
		page,
		/canStartDelegatedOperation && \(?\s*<MerchantOperationEntry/u,
		"入口又被包回條件渲染 ⇒ 不合格的列回到空白操作欄",
	);
	assert.match(page, /<MerchantOperationEntry/u);
	assert.match(page, /blockedReason=\{delegationBlockedReason\}/u);

	assert.match(
		page,
		/const delegationBlockedReason =\s*m\.delegationUnavailabilities\.length > 0\s*\?\s*unavailableLabels\(m\.delegationUnavailabilities\)\[0\]\s*:\s*undefined;/u,
		"原因不再來自 delegationUnavailabilities ⇒ client 又在自己推導",
	);
	assert.doesNotMatch(
		page,
		/StoreStatus\.|isSuspended|canStartDelegatedOperation|rowState\(m\)\.isActive\s*&&|lifecycleBlockedLabel|delegationBlockedLabel/u,
		"清單頁出現本地的代行資格判準",
	);
});

test("停用態有自己的中性樣式，且 hover／active 不再套到它身上", async () => {
	const css = await readFile(
		"src/styles/pages/DelegatedOperations.css",
		"utf8",
	);
	const ruleBody = (selector: string): string | undefined =>
		css
			.split("}")
			.find((chunk) => chunk.includes(`${selector} {`))
			?.split("{")[1];

	const disabled = ruleBody(".adm-operation-trigger:disabled");
	assert.ok(
		disabled,
		"沒有 .adm-operation-trigger:disabled ⇒ 停用按鈕沿用金色底，看起來仍可按",
	);
	assert.match(disabled, /cursor:\s*not-allowed/u);
	assert.doesNotMatch(
		disabled,
		/--hk-secondary/u,
		"停用態又用回金色 token ⇒ 與可按的入口分不出來",
	);

	for (const state of ["hover", "active"]) {
		assert.ok(
			ruleBody(`.adm-operation-trigger:${state}:not(:disabled)`),
			`.adm-operation-trigger:${state} 沒有排除 :disabled ⇒ 游標移過停用按鈕它會浮起來、換成可按的顏色`,
		);
	}
});

test("代行原因群組一進場就標示必選，與案件欄同一種寫法", () => {
	const html = renderToStaticMarkup(
		createElement(OperationPreflightDialog, {
			preflight: {
				allowed: true,
				target: {
					storeId: "2685914682",
					sellerAccountId: "2685914682",
					storeName: "陳記",
				},
				actor: { adminId: "2661027599", displayName: "alexischen" },
				reasonOptions: [
					{
						code: "seller_request",
						label: "賣家請求",
						caseReferenceRequired: false,
					},
				],
				capabilities: ["storefront.read"],
				ttlSeconds: 600,
				idleSeconds: 900,
				caseReferenceRequired: false,
			},
			requestedStoreId: "2685914682",
			onClose: () => {},
		}),
	);

	const legend = html.match(/<legend[^>]*>([\s\S]*?)<\/legend>/u);
	assert.ok(legend, "找不到代行原因群組的 legend");
	assert.match(
		legend[1],
		/（必選）/u,
		`代行原因沒有必填標示（legend 為「${legend[1]}」）⇒ 必填性只在送出失敗後才揭露，而同一張表單的案件欄一進場就講明了`,
	);
	assert.match(legend[1], /這次為什麼需要代行？/u);
});
