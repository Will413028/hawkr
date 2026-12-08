import assert from "node:assert/strict";
import { mock, test } from "node:test";
import { ProductAvailability } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { delegatedPreviewProduct } from "../features/delegated-operations/products/preview-props";
import type { DelegatedProductDetail } from "../features/delegated-operations/products/repo";
import { deriveDetailLayoutProps } from "../features/product/deriveDetailLayoutProps";
import { __setEnvForTest, getEnv } from "../lib/config/env";
import { imageUri } from "../lib/media/image";

const DETAIL: DelegatedProductDetail = {
	productId: "7495464541774413824",
	version: "19",
	name: "梨山高冷茶",
	status: "4001",
	statusLabel: "草稿",
	purchasable: false,
	publicationState: "draft",
	categoryId: "301",
	categoryName: "茶葉",
	description: { version: "1.0", blocks: [] },
	images: [
		{ assetId: "a1", imageKey: "public/product/one.jpg" },
		{ assetId: "a2", imageKey: "public/product/two.jpg" },
	],
	origin: "台中市和平區",
	hashtags: ["高山茶"],
	skus: [
		{
			skuId: "9001",
			spec: "四兩裝",
			price: "600",
			salePrice: "",
			stockQty: "12",
			unit: "3301",
			weight: "150",
			lengthCm: "10",
			widthCm: "10",
			heightCm: "10",
			shippingMethods: [
				{
					type: "3001",
					freeThreshold: "1200",
					feePayer: "3101",
				},
			],
		},
		{
			skuId: "9002",
			spec: "一斤裝",
			price: "2200",
			salePrice: "1980",
			stockQty: "3",
			unit: "3301",
			weight: "600",
			lengthCm: "20",
			widthCm: "20",
			heightCm: "20",
			shippingMethods: [
				{
					type: "3002",
					freeThreshold: "1500",
					feePayer: "3101",
				},
				{
					type: "3001",
					freeThreshold: "1200",
					feePayer: "3101",
				},
			],
		},
	],
	priceMin: "600",
	priceMax: "2200",
	stockQty: "15",
	salesCount: "0",
};

function derive(detail: DelegatedProductDetail = DETAIL) {
	return deriveDetailLayoutProps({
		product: delegatedPreviewProduct(detail, "2685914682"),
		seller: null,
		sellerStats: null,
		reviewsResult: null,
	});
}

test("預覽映射：images[].imageKey → imageKeys（漏掉＝圖庫整片空白）", () => {
	__setEnvForTest({ ...getEnv(), mediaBaseUrl: "https://m.example.com" });
	assert.deepEqual(
		derive().view.images.map((image) => imageUri(image, "card")),
		[
			"https://m.example.com/i/card/public/product/one.jpg",
			"https://m.example.com/i/card/public/product/two.jpg",
		],
	);
	__setEnvForTest(null);
});

test("預覽映射：skus[].skuId → id（漏掉＝規格鍵退成索引字串）", () => {
	assert.deepEqual(
		derive().view.skus.map((sku) => sku.id),
		["9001", "9002"],
	);
	const unmapped = deriveDetailLayoutProps({
		product: { skus: DETAIL.skus },
		seller: null,
		sellerStats: null,
		reviewsResult: null,
	});
	assert.deepEqual(
		unmapped.view.skus.map((sku) => sku.id),
		["0", "1"],
		"derive 的 id fallback 已改變，這條反向斷言失去鑑別力",
	);
});

test("預覽映射：skus[].spec → skuName（漏掉＝規格名變成「規格 N」）", () => {
	assert.deepEqual(
		derive().view.skus.map((sku) => sku.name),
		["四兩裝", "一斤裝"],
	);
	const unmapped = deriveDetailLayoutProps({
		product: { skus: DETAIL.skus },
		seller: null,
		sellerStats: null,
		reviewsResult: null,
	});
	assert.deepEqual(
		unmapped.view.skus.map((sku) => sku.name),
		["規格 1", "規格 2"],
		"derive 的規格名 fallback 已改變，這條反向斷言失去鑑別力",
	);
});

test("預覽不借用評價：rating／reviewCount／reviews 全部缺席 → 尚無評價", () => {
	const derived = derive();
	const product = delegatedPreviewProduct(DETAIL, "2685914682");
	assert.equal(product.rating, undefined);
	assert.equal(product.reviewCount, undefined);
	assert.equal(product.reviews, undefined);
	assert.deepEqual(derived.reviews, []);
	assert.equal(derived.reviewTotal, 0);
});

test("預覽注入 storeId，否則整張賣家卡不畫", () => {
	assert.equal(derive().sellerStoreId, "2685914682");
	const withoutStore = deriveDetailLayoutProps({
		product: delegatedPreviewProduct(DETAIL, ""),
		seller: null,
		sellerStats: null,
		reviewsResult: null,
	});
	assert.equal(withoutStore.sellerStoreId, "");
});

test("預覽真的渲染得出來，且畫面上沒有通往買家公開面的連結", async () => {
	const React = (await import("react")).default;
	mock.module("next/image", {
		defaultExport: ({ alt, src }: { alt?: string; src?: string }) =>
			React.createElement("img", { alt: alt ?? "", src: String(src ?? "") }),
	});
	const anonymousAuth = { status: "guest", identity: null, activeRole: null };
	mock.module("@/lib/auth/context", {
		namedExports: {
			AuthProvider: ({ children }: { children: React.ReactNode }) => children,
			useAuth: () => anonymousAuth,
			useOptionalAuth: () => anonymousAuth,
		},
	});
	const { renderToStaticMarkup } = await import("react-dom/server");
	const { withAppRouter } = await import("./mocks/app-router");
	const { QueryClient, QueryClientProvider } = await import(
		"@tanstack/react-query"
	);
	const ProductDetailLayout = (
		await import("../features/product/ProductDetailLayout")
	).default;

	const { IntlTestWrapper } = await import("./mocks/intl-test-wrapper");
	const withProviders = (node: React.ReactElement) =>
		withAppRouter(
			React.createElement(
				IntlTestWrapper,
				null,
				React.createElement(
					QueryClientProvider,
					{ client: new QueryClient() },
					node,
				),
			),
		);

	const derived = derive();
	const html = renderToStaticMarkup(
		withProviders(
			React.createElement(ProductDetailLayout, {
				...derived,
				previewMode: true,
				productId: DETAIL.productId,
				sellerIntroSlot: React.createElement("aside", null, "梨山盛花園"),
			}),
		),
	);

	assert.ok(html.includes("梨山高冷茶"), "商品名沒有渲染出來");
	assert.ok(
		html.includes("四兩裝"),
		"規格名沒有渲染出來（映射在渲染路徑上失效）",
	);
	assert.ok(html.includes("梨山盛花園"), "自繪賣家卡沒有掛上去");

	assert.ok(
		html.includes("此商品已停售"),
		"不可購買的商品在預覽裡沒有畫出任何不可購買的字樣——代行者看不出買家買不到它",
	);
	assert.ok(
		!html.includes("補貨通知"),
		"預覽不得渲染補貨通知鈕：它會用操作者的買家身分打 /app/* 請求",
	);

	const activeHtml = renderToStaticMarkup(
		withProviders(
			React.createElement(ProductDetailLayout, {
				...derive({
					...DETAIL,
					status: "4004",
					statusLabel: "已啟用",
					purchasable: true,
					publicationState: "4012",
					skus: DETAIL.skus.map((sku) => ({ ...sku, stockQty: "10" })),
				}),
				previewMode: true,
				productId: DETAIL.productId,
				sellerIntroSlot: React.createElement("aside", null, "梨山盛花園"),
			}),
		),
	);
	assert.ok(
		!activeHtml.includes("此商品已停售"),
		"可購買的商品被誤判成不可購買",
	);

	for (const forbidden of [
		'href="/products/',
		'href="/market/',
		'href="/sellers/',
	]) {
		assert.ok(
			!html.includes(forbidden),
			`預覽畫面含 ${forbidden} ⇒ 代行者點下去會離開工作區（草稿還是 404）`,
		);
	}

	const live = renderToStaticMarkup(
		withProviders(
			React.createElement(ProductDetailLayout, {
				...derived,
				previewMode: false,
				productId: DETAIL.productId,
			}),
		),
	);
	assert.ok(
		live.includes('href="/market/products?categories='),
		"非預覽模式也沒有麵包屑連結 ⇒ ② 的斷言沒有鑑別力",
	);
});

test("預覽映射：purchasable=false 必須傳到 derive 之後（漏掉＝草稿顯示成可以購買）", () => {
	assert.equal(
		delegatedPreviewProduct(DETAIL, "2685914682").purchasable,
		false,
		"mapper 必須帶出 purchasable",
	);
	assert.ok(
		derive().view.skus.every(
			(sku) => sku.availability === ProductAvailability.DISCONTINUED,
		),
		"derive 之後每個規格仍必須不可購買 —— 這是畫面真正吃到的值",
	);

	assert.equal(
		derive({
			...DETAIL,
			status: "4004",
			statusLabel: "已啟用",
			purchasable: true,
			publicationState: "published",
			skus: DETAIL.skus.map((sku) => ({ ...sku, stockQty: "10" })),
		}).view.skus.every(
			(sku) => sku.availability === ProductAvailability.IN_STOCK,
		),
		true,
	);
});

test("預覽映射：publicationState 必須傳到 derive 之後", () => {
	assert.equal(
		delegatedPreviewProduct(DETAIL, "2685914682").publicationState,
		"draft",
	);
});
