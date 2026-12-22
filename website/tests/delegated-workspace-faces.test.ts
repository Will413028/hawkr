import assert from "node:assert/strict";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import test from "node:test";
import {
	DELEGATED_AREA_CAPABILITY,
	delegatedHref,
} from "../features/delegated-operations/nav-policy";
import type { ApiEnvelope } from "../lib/api/client";
import type { RepoFetcher } from "../lib/api/delegated";
import {
	createDelegatedPostRepo,
	createDelegatedStorefrontRepo,
	DelegatedRepoNotWiredError,
} from "../lib/seller-data/delegated-repos";

const STORE_ID = "2685914682";
const META = {};

interface Sent {
	path: string;
	method: string;
	json?: Record<string, unknown>;
	idempotencyKey?: string;
}

function recorder(data: unknown = {}) {
	const sent: Sent[] = [];
	const fetcher = (async <T>(
		path: string,
		opts: {
			method?: string;
			json?: unknown;
			idempotencyKey?: string;
		} = {},
	) => {
		sent.push({
			path,
			method: opts.method ?? "GET",
			json: opts.json as Record<string, unknown> | undefined,
			idempotencyKey: opts.idempotencyKey,
		});
		return { code: 0, data: data as T } satisfies ApiEnvelope<T>;
	}) as RepoFetcher;
	return { sent, fetcher };
}

function stubSeller(
	getMyStore: () => Promise<unknown> = async () => {
		throw new Error("getMyStore was not expected");
	},
) {
	return { getMyStore } as never;
}

test("店面：讀取店面走 SellerAppService.GetMyStore，回傳店家的幣別", async () => {
	const { fetcher, sent } = recorder();
	const response = { store: { currencyCode: "TWD" } };
	let calls = 0;
	const repo = createDelegatedStorefrontRepo(
		fetcher,
		STORE_ID,
		stubSeller(async () => {
			calls += 1;
			return response;
		}),
	);

	assert.equal(await repo.fetchMyStore(), response);
	assert.equal(calls, 1);
	assert.deepEqual(sent, []);
});

test("店面：請求照樣送出，503 原樣交給呼叫端，不轉換任何資料", async () => {
	const unavailable = new Error("503");
	const sent: Sent[] = [];
	const fetcher = (async (
		path: string,
		opts: { method?: string; json?: unknown; idempotencyKey?: string } = {},
	) => {
		sent.push({
			path,
			method: opts.method ?? "GET",
			json: opts.json as Record<string, unknown> | undefined,
			idempotencyKey: opts.idempotencyKey,
		});
		throw unavailable;
	}) as RepoFetcher;
	const repo = createDelegatedStorefrontRepo(fetcher, STORE_ID, stubSeller());

	await assert.rejects(
		() => repo.updateMyStore({ etag: "1", storeName: "梨山盛花園" }, META),
		unavailable,
	);
	await assert.rejects(
		() => repo.updateStoreLogo("1", "stg_logo_1", META),
		unavailable,
	);
	await assert.rejects(
		() => repo.updateStoreCover("1", "stg_cover_1", META),
		unavailable,
	);

	assert.deepEqual(
		sent.map((s) => `${s.method} ${s.path}`),
		[
			`PATCH /storefront/${STORE_ID}`,
			`POST /storefront/${STORE_ID}/logo`,
			`POST /storefront/${STORE_ID}/cover`,
		],
	);
	assert.deepEqual(sent[0].json, {});
	assert.equal(sent[1].json?.stagedToken, "stg_logo_1");
});

test("店面：萬一回應成功也不讀它（還沒有契約的形狀不猜）", async () => {
	const { fetcher } = recorder({ storeId: STORE_ID, name: "梨山盛花園" });
	const repo = createDelegatedStorefrontRepo(fetcher, STORE_ID, stubSeller());

	await assert.rejects(
		() => repo.updateMyStore({ etag: "1", prize: "x" }, META),
		DelegatedRepoNotWiredError,
	);
});

test("貼文：建立一律是未發布，發布是第二支端點", async () => {
	const { sent, fetcher } = recorder({
		auditLogId: "8001",
		version: "0",
		resource: { postId: "7001", version: "0" },
	});
	const repo = createDelegatedPostRepo(fetcher, STORE_ID);

	const created = await repo.createSellerPost(
		{
			content: "秋意漸濃",
			stagedToken: "stg_1",
			productId: "9001",
			tags: ["梨山"],
		},
		META,
	);
	assert.equal(created.version, "0");
	await repo.publish(
		String(created.id),
		{ ...META, expectedVersion: created.version },
		{ publishMode: "immediate" },
	);

	assert.equal(sent[0].path, `/posts/${STORE_ID}`);
	assert.deepEqual(sent[0].json, {
		content: "秋意漸濃",
		stagedTokens: ["stg_1"],
		tags: ["梨山"],
		productIds: ["9001"],
	});
	assert.ok(!("publishMode" in (sent[0].json ?? {})));
	assert.equal(sent[1].path, `/posts/${STORE_ID}/7001/publish`);
	assert.equal(sent[1].json?.publishMode, "immediate");
	assert.equal(sent[1].json?.expectedVersion, "0");
	assert.notEqual(sent[0].idempotencyKey, sent[1].idempotencyKey);
});

test("貼文：刪除在代行沒有端點（能做的是下架）", async () => {
	const { sent, fetcher } = recorder();
	const repo = createDelegatedPostRepo(fetcher, STORE_ID);
	await assert.rejects(() => repo.deleteSellerPost("7001"));
	assert.equal(sent.length, 0);
});

test("逐面路由是薄殼，內容 import 既有賣家中心元件", () => {
	const faces: [string, string][] = [
		["storefront", "features/seller-center/profile/SellerProfileClient"],
		["products", "features/seller-center/products"],
		["posts", "features/seller-center/posts/SellerPostsClient"],
		["posts/new", "features/seller-center/posts/PostComposeClient"],
	];
	for (const [face, source] of faces) {
		const file = readFileSync(
			`app/(delegated)/adm/[sessionId]/${face}/page.tsx`,
			"utf8",
		);
		assert.match(file, new RegExp(source.replace(/\//g, "\\/")), face);
		assert.doesNotMatch(
			file,
			/useQuery|fetch\(|authedFetch|delegatedFetch/u,
			face,
		);
	}
});

test("代行工作區的 source 不出現 useQueryIdentity／queryKeys.seller／queryKeys.buyer", () => {
	const files = [
		"features/delegated-operations/state/DelegatedSellerDataProvider.tsx",
		"lib/seller-data/delegated-repos.ts",
		"app/(delegated)/adm/[sessionId]/storefront/page.tsx",
		"app/(delegated)/adm/[sessionId]/products/page.tsx",
		"app/(delegated)/adm/[sessionId]/posts/page.tsx",
		"app/(delegated)/adm/[sessionId]/posts/new/page.tsx",
	];
	for (const file of files) {
		const source = readFileSync(file, "utf8");
		assert.doesNotMatch(source, /useQueryIdentity/u, file);
		assert.doesNotMatch(source, /queryKeys\.seller\./u, file);
		assert.doesNotMatch(source, /queryKeys\.buyer\./u, file);
	}
});

test("nav-policy 的可操作段 ↔ 工作區的具名路由目錄，雙向對得起來", () => {
	const workspaceRoot = "app/(delegated)/adm/[sessionId]";
	const prefix = "/adm/0196a2b0-0000-7000-8000-000000000001/";
	const operableSegments = Object.keys(DELEGATED_AREA_CAPABILITY).map((href) =>
		delegatedHref(href, "0196a2b0-0000-7000-8000-000000000001").slice(
			prefix.length,
		),
	);
	assert.ok(operableSegments.length > 0, "可操作段不應為空");

	for (const segment of operableSegments) {
		assert.ok(
			existsSync(`${workspaceRoot}/${segment}/page.tsx`),
			`${segment}：nav-policy 宣告可操作，卻沒有具名路由 ⇒ 會落到空狀態頁`,
		);
	}

	const named = readdirSync(workspaceRoot, { withFileTypes: true })
		.filter((entry) => entry.isDirectory() && entry.name !== "[...area]")
		.map((entry) => entry.name);
	for (const segment of named) {
		assert.ok(
			operableSegments.includes(segment),
			`${segment}：有具名路由，但 nav-policy 沒有宣告它可操作`,
		);
	}
});

test("建立商品：兩個入口與具名路由對得起來", () => {
	const topNav = readFileSync(
		"features/delegated-operations/components/AdmTopNav.tsx",
		"utf8",
	);
	const list = readFileSync(
		"features/seller-center/products/ProductsPage.tsx",
		"utf8",
	);

	assert.match(topNav, /＋ 上架新商品/u);
	assert.match(topNav, /products\/new/u);
	assert.match(topNav, /hasCapability\("products\.write"\)/u);

	assert.match(list, /routes\.newHref/u);
	assert.match(list, /hasCapability\("products\.write"\)/u);
	assert.match(list, /canWrite && \(/u);

	assert.ok(
		existsSync("app/(delegated)/adm/[sessionId]/products/new/page.tsx"),
		"缺具名路由 ⇒ CTA 會落到空狀態頁",
	);
});

test("版本衝突：共用編輯器與單筆上下架都提供兩個出口", () => {
	const editor = readFileSync(
		"features/product-editor/ProductEditorPage.tsx",
		"utf8",
	);
	const messages = JSON.parse(readFileSync("messages/zh-TW.json", "utf8"));
	const list = readFileSync(
		"features/seller-center/products/ProductsPage.tsx",
		"utf8",
	);

	assert.match(editor, /editor\.reload\(\)/u);
	assert.match(editor, /editor\.keepMine\(\)/u);
	assert.match(messages.productEditor.conflict.reload, /重新載入最新版本/u);
	assert.match(messages.productEditor.conflict.keepMine, /保留我的內容/u);

	assert.match(list, /t\("actionConflict"\)/u);
	assert.match(list, /t\("batchConflict"\)/u);
	assert.equal(typeof messages.sellerCenter.products.actionConflict, "string");
	assert.equal(typeof messages.sellerCenter.products.batchConflict, "string");
});

test("/adm/{storeId} 的導向在 next.config，不在 server component", () => {
	assert.ok(
		!existsSync("app/(delegated)/adm/[sessionId]/page.tsx"),
		"別名頁回來了 ⇒ 導向又會降級成 200 包 RSC payload",
	);
	const config = readFileSync("next.config.ts", "utf8");
	assert.match(
		config,
		/source:\s*"\/adm\/:sessionId\([^"]+\)",\s*destination:\s*"\/adm\/:sessionId\/products",\s*permanent:\s*false/u,
	);
});
