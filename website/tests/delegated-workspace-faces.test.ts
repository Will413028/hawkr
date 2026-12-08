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
	createDelegatedProductRepo,
	createDelegatedStorefrontRepo,
	DelegatedRepoNotWiredError,
	mapDelegatedProductItem,
} from "../lib/seller-data/delegated-repos";

const STORE_ID = "2685914682";
const META = { operationReason: "協助完成新品上架", notifySeller: true };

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
	const repo = createDelegatedStorefrontRepo(fetcher, STORE_ID);

	await assert.rejects(() => repo.fetchMyStore(), unavailable);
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
			`GET /storefront/${STORE_ID}`,
			`PATCH /storefront/${STORE_ID}`,
			`POST /storefront/${STORE_ID}/logo`,
			`POST /storefront/${STORE_ID}/cover`,
		],
	);
	assert.deepEqual(sent[1].json, {
		operationReason: "協助完成新品上架",
		notifySeller: true,
	});
	assert.equal(sent[2].json?.stagedToken, "stg_logo_1");
});

test("店面：萬一回應成功也不讀它（還沒有契約的形狀不猜）", async () => {
	const { fetcher } = recorder({ storeId: STORE_ID, name: "梨山盛花園" });
	const repo = createDelegatedStorefrontRepo(fetcher, STORE_ID);

	await assert.rejects(() => repo.fetchMyStore(), DelegatedRepoNotWiredError);
	await assert.rejects(
		() => repo.updateMyStore({ etag: "1", prize: "x" }, META),
		DelegatedRepoNotWiredError,
	);
});

test("寫入缺 operationReason：當場 throw，一個請求都不送", async () => {
	const { sent, fetcher } = recorder();
	const storefront = createDelegatedStorefrontRepo(fetcher, STORE_ID);
	const products = createDelegatedProductRepo(fetcher, STORE_ID);
	const posts = createDelegatedPostRepo(fetcher, STORE_ID);

	await assert.rejects(() =>
		storefront.updateMyStore({ etag: "1", prize: "x" }),
	);
	await assert.rejects(() => products.updateProductStatus("1", "4004"));
	await assert.rejects(() => posts.createSellerPost({ content: "x" }));
	await assert.rejects(() =>
		storefront.updateMyStore(
			{ etag: "1", prize: "x" },
			{ operationReason: "   " },
		),
	);

	assert.equal(sent.length, 0);
});

test("商品：上下架打的是兩支命令端點，body 只有共通三欄", async () => {
	const { sent, fetcher } = recorder();
	const repo = createDelegatedProductRepo(fetcher, STORE_ID);

	await repo.updateProductStatus("905", "4004", {
		...META,
		expectedVersion: "12",
	});
	await repo.updateProductStatus("905", "4003", {
		...META,
		expectedVersion: "13",
	});

	assert.deepEqual(
		sent.map((call) => `${call.method} ${call.path}`),
		[
			`POST /products/${STORE_ID}/905/publish`,
			`POST /products/${STORE_ID}/905/unpublish`,
		],
	);
	assert.deepEqual(sent[0].json, {
		expectedVersion: "12",
		operationReason: META.operationReason,
		notifySeller: true,
	});
});

test("商品：刪除與編輯在代行沒有出口，會 reject 而不是靜默打賣家端點", async () => {
	const { sent, fetcher } = recorder();
	const repo = createDelegatedProductRepo(fetcher, STORE_ID);

	await assert.rejects(() => repo.deleteProduct("905"));
	await assert.rejects(() => repo.fetchSellerProductEdit("905"));
	await assert.rejects(() => repo.updateProduct("905", {}));
	assert.equal(sent.length, 0);
});

test("商品：建立打 POST .../products，body 是代行契約的形狀", async () => {
	const { sent, fetcher } = recorder({
		auditLogId: "8100",
		version: "0",
		resource: { productId: "9100", version: "0" },
	});
	const repo = createDelegatedProductRepo(fetcher, STORE_ID);

	const created = await repo.createProduct(
		{
			name: "梨山高山高麗菜",
			categoryId: "527",
			origin: "台灣 梨山",
			description: {
				version: "1.0",
				blocks: [
					{
						type: "image",
						imageKey: "product/a.jpg",
						imageUrl: "https://cdn.example/i/original/product/a.jpg",
					},
				],
			},
			images: [{ stagedToken: "stg_1" }],
			skus: [
				{
					skuName: "3 台斤裝",
					price: "300",
					stockQty: "8",
					unit: "3302",
					weight: "1.8",
					lengthCm: "30",
					widthCm: "20",
					heightCm: "15",
				},
			],
		},
		META,
	);

	assert.equal(sent[0].method, "POST");
	assert.equal(sent[0].path, `/products/${STORE_ID}`);
	assert.ok(sent[0].idempotencyKey);
	assert.deepEqual(sent[0].json, {
		operationReason: META.operationReason,
		notifySeller: true,
		name: "梨山高山高麗菜",
		categoryId: "527",
		description: {
			version: "1.0",
			blocks: [{ type: "image", imageKey: "product/a.jpg" }],
		},
		images: [{ stagedToken: "stg_1" }],
		skus: [
			{
				spec: "3 台斤裝",
				price: "300",
				salePrice: "",
				stockQty: "8",
				unit: "3302",
				weight: "1.8",
				lengthCm: "30",
				widthCm: "20",
				heightCm: "15",
			},
		],
		origin: "台灣 梨山",
	});
	assert.ok(!("expectedVersion" in (sent[0].json ?? {})));
	for (const forbidden of ["status", "updateHashtags", "idempotencyKey"]) {
		assert.ok(!(forbidden in (sent[0].json ?? {})), forbidden);
	}
	assert.equal(created.id, "9100");
	assert.equal(created.version, "0");
});

test("商品：建立時帶了 expectedVersion 也不會漏進 body", async () => {
	const { sent, fetcher } = recorder({ resource: { productId: "1" } });
	const repo = createDelegatedProductRepo(fetcher, STORE_ID);

	await repo.createProduct(
		{ name: "x", categoryId: "527", skus: [] },
		{ ...META, expectedVersion: "12" },
	);

	assert.ok(!("expectedVersion" in (sent[0].json ?? {})));
});

test("商品列表：DTO 的字串數字換算成列表元件吃的形狀，version 一起帶出來", async () => {
	const { sent, fetcher } = recorder({
		records: [
			{
				productId: "9001",
				version: "12",
				name: "梨山高山高麗菜",
				status: "4004",
				priceMin: "120",
				priceMax: "120",
				stockQty: "18",
				salesCount: "42",
				imageKey: "product/a.jpg",
				categoryName: "蔬菜",
			},
		],
		total: "12",
		page: "1",
		pageSize: "20",
	});
	const repo = createDelegatedProductRepo(fetcher, STORE_ID);

	const result = await repo.fetchSellerProducts({ page: 2, pageSize: 10 });

	assert.equal(sent[0].path, `/products/${STORE_ID}?page=2&page_size=10`);
	assert.equal(result.total, 12);
	assert.deepEqual(mapDelegatedProductItem({ productId: "1" }).id, "1");
	assert.equal(result.records[0].id, "9001");
	assert.equal(result.records[0].version, "12");
	assert.equal(result.records[0].stock, 18);
	assert.equal(result.records[0].main_image, "product/a.jpg");
});

test("商品批次下架：整批一個旗標、逐項 expectedVersion、上限 50", async () => {
	const { sent, fetcher } = recorder({
		requested: "2",
		succeeded: "1",
		failed: "1",
		results: [
			{ productId: "1", ok: true, code: 0, version: "13", auditLogId: "a1" },
			{ productId: "2", ok: false, code: 9266, version: "", auditLogId: "" },
		],
	});
	const repo = createDelegatedProductRepo(fetcher, STORE_ID);

	const result = await repo.batchUnpublish(
		[
			{ productId: "1", expectedVersion: "12" },
			{ productId: "2", expectedVersion: "7" },
		],
		META,
	);

	assert.equal(sent[0].path, `/products/${STORE_ID}/batch-unpublish`);
	assert.deepEqual(sent[0].json, {
		operationReason: META.operationReason,
		notifySeller: true,
		items: [
			{ productId: "1", expectedVersion: "12" },
			{ productId: "2", expectedVersion: "7" },
		],
	});
	assert.equal(result.failed, 1);
	assert.equal(result.results[1].code, 9266);

	await assert.rejects(() =>
		repo.batchUnpublish(
			Array.from({ length: 51 }, (_, i) => ({
				productId: String(i),
				expectedVersion: "1",
			})),
			META,
		),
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
		operationReason: META.operationReason,
		notifySeller: true,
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
			`app/(delegated)/adm/[storeId]/${face}/page.tsx`,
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
		"app/(delegated)/adm/[storeId]/storefront/page.tsx",
		"app/(delegated)/adm/[storeId]/products/page.tsx",
		"app/(delegated)/adm/[storeId]/posts/page.tsx",
		"app/(delegated)/adm/[storeId]/posts/new/page.tsx",
	];
	for (const file of files) {
		const source = readFileSync(file, "utf8");
		assert.doesNotMatch(source, /useQueryIdentity/u, file);
		assert.doesNotMatch(source, /queryKeys\.seller\./u, file);
		assert.doesNotMatch(source, /queryKeys\.buyer\./u, file);
	}
});

test("nav-policy 的可操作段 ↔ 工作區的具名路由目錄，雙向對得起來", () => {
	const workspaceRoot = "app/(delegated)/adm/[storeId]";
	const prefix = "/adm/1/";
	const operableSegments = Object.keys(DELEGATED_AREA_CAPABILITY).map((href) =>
		delegatedHref(href, "1").slice(prefix.length),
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

test("建立商品：兩個入口、具名路由、資料層，四者對得起來", () => {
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

	assert.match(list, /＋ 上架新商品/u);
	assert.match(list, /hasCapability\("products\.write"\)/u);
	assert.match(list, /delegated && canWrite/u);

	assert.ok(
		existsSync("app/(delegated)/adm/[storeId]/products/new/page.tsx"),
		"缺具名路由 ⇒ CTA 會落到空狀態頁",
	);

	const repos = readFileSync("lib/seller-data/delegated-repos.ts", "utf8");
	assert.doesNotMatch(
		repos,
		/createProduct\(\)\s*\{\s*return Promise\.reject/u,
		"createProduct 又變回 throw ⇒ 入口會變成死按鈕",
	);
});

test("版本衝突 9266：編輯頁與單筆上下架都提供兩個出口", () => {
	const edit = readFileSync(
		"features/delegated-operations/products/DelegatedProductEditPage.tsx",
		"utf8",
	);
	const list = readFileSync(
		"features/seller-center/products/ProductsPage.tsx",
		"utf8",
	);

	for (const [name, source] of [
		["編輯頁", edit],
		["商品列表", list],
	] as const) {
		assert.match(source, /重新載入最新版本/u, name);
		assert.match(source, /複製我的內容/u, name);
	}

	assert.match(list, /e\.code === 9266/u);
	assert.match(list, /setStatusConflict/u);
});

test("/adm/{storeId} 的導向在 next.config，不在 server component", () => {
	assert.ok(
		!existsSync("app/(delegated)/adm/[storeId]/page.tsx"),
		"別名頁回來了 ⇒ 導向又會降級成 200 包 RSC payload",
	);
	const config = readFileSync("next.config.ts", "utf8");
	assert.match(
		config,
		/source:\s*"\/adm\/:storeId\(\\\\d\+\)",\s*destination:\s*"\/adm\/:storeId\/products",\s*permanent:\s*false/u,
	);
});
