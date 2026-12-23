import {
	expect,
	type Page,
	type Request,
	type Route,
	test,
} from "@playwright/test";
import {
	DYNAMIC_ROUTE_CATALOG,
	type DynamicRouteAccess,
} from "./helpers/dynamic-route-catalog";
import { captureHydrationDiagnostics } from "./helpers/hydration-diagnostics";
import {
	catalogPublicMethod,
	couponMethod,
	fulfillConnect,
	GET_MY_SHIPPING_PROFILE_URL,
	LIST_MY_SHIPPING_OPTIONS_URL,
	LIST_MY_SHIPPING_PROFILES_URL,
	LIST_SHIPPING_ZONE_TEMPLATES_URL,
	type MockStore,
	mockBuyerAddresses,
	mockChatConversations,
	mockMyKyc,
	mockMyStore,
	orderingMethod,
	setupGatewayMocks,
	socialMethod,
} from "./helpers/mock-gateway";
import { assertNoResidualLoading } from "./helpers/page-stability";
import { isKnownNonEnforcingConsoleError } from "./helpers/runtime-console";
import { gotoStreamed } from "./helpers/streamed-navigation";

const ACTIVE_ROLE_KEY = "hkui:auth:active-role";
const LOADER_KEY = "hawkr:initial-loader-seen";

const BUYER_ACCOUNT_ID = 300;
const SELLER_ID = "200";
const BUYER_ID = "300";
const POST_ID = "400";
const PUBLICATION_ID = "0190a000-0000-7000-8000-000000000004";
const PRODUCT_ID = "500";
const ORDER_NO = "HK-ROUTE-SMOKE";
const CASE_NO = "AS-ROUTE-SMOKE";
const COUPON_ID = "900";
const SHIPPING_PROFILE_ID = "700";

type UserRole = Exclude<DynamicRouteAccess, "public">;
type ApiMethod = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

interface ApiMock {
	method?: ApiMethod;
	path: string;
	data: unknown;
}

interface RequiredRequest {
	method: ApiMethod;
	path: string;
	query?: Record<string, string>;
}

interface SeenRequest {
	method: string;
	path: string;
	url: string;
}

interface DynamicRouteCase {
	id: string;
	pattern: string;
	role: UserRole;
	url: string;
	pathname: string;
	mocks: readonly ApiMock[];
	requiredRequests: readonly RequiredRequest[];

	setup?(page: Page): Promise<void>;
	assertVisible(page: Page): Promise<void>;
}

function crmMethod(method: string): RegExp {
	return new RegExp(
		`/api/connect/hawkr\\.crm\\.v1alpha1\\.CrmAppService/${method}(?:\\?|$)`,
	);
}

const SELLER_STORE: MockStore = {
	id: SELLER_ID,
	storeName: "路由測試商店",
};

const ORDER_FIXTURE = {
	orderNo: ORDER_NO,
	storeId: SELLER_ID,
	sellerName: "路由測試商店",
	buyerId: BUYER_ID,
	buyerName: "路由測試買家",
	status: "delivered",
	totalActualAmount: "120",
	totalOriginalAmount: "120",
	createdAt: 1767225600000,
	canReview: true,
	canRefund: true,
	items: [
		{
			orderItemId: "701",
			productId: PRODUCT_ID,
			skuId: "sku-1",
			productName: "路由測試青菜",
			unitPrice: "120",
			quantity: "1",
			reviewed: false,
		},
	],
	shipping: {
		receiverName: "路由測試收件人",
		receiverPhone: "0912345678",
		address: "臺北市中正區測試路1號",
		method: "3001",
	},
};

function buyerOrderSetup(status: string, reviewState: string) {
	const money = (units: string) => ({ currencyCode: "TWD", units });
	return async (page: Page) => {
		await page.route(orderingMethod("GetOrder"), (route) =>
			fulfillConnect(route, {
				order: {
					orderNo: ORDER_NO,
					status,
					source: "ORDER_SOURCE_CATALOG",
					store: {
						id: SELLER_ID,
						name: "路由測試商店",
						status: "STORE_CARD_STATUS_OPEN",
					},
					lines: [
						{
							id: "701",
							productId: PRODUCT_ID,
							skuId: "1",
							productTitle: "路由測試青菜",
							quantity: 1,
							unitPrice: money("120"),
							lineTotal: money("120"),
							reviewState,
						},
					],
					amounts: {
						itemsSubtotal: money("120"),
						shippingFee: money("0"),
						discountAmount: money("0"),
						payableAmount: money("120"),
					},
					recipient: {
						name: "路由測試收件人",
						phone: "0912345678",
						address: {
							regionCode: "TW",
							administrativeArea: "63000",
							locality: "63000050",
							addressLines: ["測試路1號"],
						},
					},
					timeline: {
						placedAt: "2026-01-01T00:00:00Z",
						completionDueAt: "2026-01-08T00:00:00Z",
					},
				},
			}),
		);
	};
}

async function sellerOrderSetup(page: Page): Promise<void> {
	const money = (units: string) => ({ currencyCode: "TWD", units });
	await page.route(orderingMethod("GetSellerOrder"), (route) =>
		fulfillConnect(route, {
			order: {
				orderNo: ORDER_NO,
				status: "ORDER_STATUS_PAID",
				source: "ORDER_SOURCE_CATALOG",
				buyer: { buyerId: BUYER_ID, displayName: "路由測試買家" },
				lines: [
					{
						id: "701",
						productId: PRODUCT_ID,
						skuId: "1",
						productTitle: "路由測試青菜",
						quantity: 1,
						unitPrice: money("120"),
						lineTotal: money("120"),
					},
				],
				amounts: {
					itemsSubtotal: money("120"),
					shippingFee: money("0"),
					discountAmount: money("0"),
					payableAmount: money("120"),
				},
				recipient: {
					name: "路由測試收件人",
					phone: "0912345678",
					address: {
						regionCode: "TW",
						administrativeArea: "63000",
						locality: "63000050",
						addressLines: ["測試路1號"],
					},
				},
				timeline: {
					placedAt: "2026-01-01T00:00:00Z",
					paidAt: "2026-01-01T00:00:00Z",
					handlingDueAt: "2026-01-04T00:00:00Z",
				},
			},
		}),
	);
	await page.route(
		/\/api\/connect\/hawkr\.seller\.v1alpha1\.SellerAppService\/GetMyOrderEarnings(?:\?|$)/,
		(route) =>
			fulfillConnect(route, {
				netAmount: money("0"),
			}),
	);
}

const AFTER_SALE_FIXTURE = {
	caseNo: CASE_NO,
	orderNo: ORDER_NO,
	buyerId: String(BUYER_ACCOUNT_ID),
	buyerName: "路由測試買家",
	sellerName: "路由測試商店",
	status: "0",
	reason: "5001",
	description: "路由測試售後說明",
	refundableAmount: "120",
	returnShipmentNo: "",
	returnShippingMethod: "",
	createdAt: "2026-01-01T00:00:00Z",
	items: [
		{
			orderItemId: "701",
			productName: "路由測試青菜",
			skuName: "一份",
			quantity: 1,
			unitPrice: "120",
		},
	],
	evidence: [],
	resolutions: [],
};

function chatSetup(
	side: "buyer" | "store",
	targetId: string,
	targetNickname: string,
) {
	return async (page: Page) => {
		await mockChatConversations(page, side, [
			{ id: "conv-route-1", peerId: targetId, peerName: targetNickname },
		]);
		await page.route(catalogPublicMethod("ListProducts"), (route) =>
			fulfillConnect(route, { products: [], nextPageToken: "" }),
		);
	};
}

async function assertHeading(page: Page, name: string | RegExp) {
	await expect(page.getByRole("heading", { name }).first()).toBeVisible();
}

async function assertText(page: Page, text: string | RegExp) {
	await expect(
		page.getByText(text, { exact: typeof text === "string" }).first(),
	).toBeVisible();
}

const ROUTE_CASES: readonly DynamicRouteCase[] = [
	{
		id: "buyer-address-edit",
		pattern: "/account/addresses/[id]/edit",
		role: "buyer",
		url: "/account/addresses/101/edit",
		pathname: "/account/addresses/101/edit",
		mocks: [],
		async setup(page) {
			await mockBuyerAddresses(page, [
				{
					id: "101",
					receiverName: "路由測試收件人",
					receiverPhone: "0912345678",
					locality: "63000050",
					addressLine: "測試路1號",
					defaultAddress: true,
				},
			]);
		},
		requiredRequests: [],
		async assertVisible(page) {
			await assertHeading(page, "編輯地址");
			await expect(page.getByLabel("收件人姓名")).toHaveValue("路由測試收件人");
		},
	},
	{
		id: "buyer-after-sale-detail",
		pattern: "/account/after-sales/[caseNo]",
		role: "buyer",
		url: `/account/after-sales/${CASE_NO}`,
		pathname: `/account/after-sales/${CASE_NO}`,
		mocks: [
			{
				path: `/app/after_sales/${CASE_NO}`,
				data: AFTER_SALE_FIXTURE,
			},
		],
		requiredRequests: [{ method: "GET", path: `/app/after_sales/${CASE_NO}` }],
		async assertVisible(page) {
			await assertHeading(page, "售後案件");
			await assertText(page, new RegExp(`#${CASE_NO}`));
			await assertHeading(page, "申請內容");
			await assertText(page, "路由測試青菜");
		},
	},
	{
		id: "buyer-message-thread",
		pattern: "/account/messages/[targetId]",
		role: "buyer",
		url: `/account/messages/${SELLER_ID}`,
		pathname: `/account/messages/${SELLER_ID}`,
		mocks: [],
		setup: chatSetup("buyer", SELLER_ID, "路由測試賣家"),
		requiredRequests: [],
		async assertVisible(page) {
			const thread = page.getByRole("region", { name: "對話內容" });
			await expect(thread).toBeVisible();
			await expect(
				thread.getByText("路由測試賣家", { exact: true }).first(),
			).toBeVisible();
			await expect(
				thread.getByText("打個招呼，開啟與路由測試賣家的對話吧。", {
					exact: true,
				}),
			).toBeVisible();
		},
	},
	{
		id: "buyer-procurement-assistant-demo",
		pattern: "/account/messages/assistant/[conversationId]",
		role: "buyer",
		url: "/account/messages/assistant/demo",
		pathname: "/account/messages/assistant/demo",
		mocks: [],
		requiredRequests: [],
		async assertVisible(page) {
			const workspace = page.locator('[data-assistant-mode="live"]');
			await expect(workspace).toBeVisible();
			await expect(
				workspace.getByText("Hawkr Agent", { exact: true }).first(),
			).toBeVisible();
			await expect(
				workspace.locator(":scope > .thread-page__head"),
			).toBeVisible();
			await expect(
				workspace.locator(":scope > .thread-page__body"),
			).toBeVisible();
			await assertText(
				page,
				"告訴我你想採購什麼——品項、數量、預算與到貨日，想到什麼先說什麼。",
			);

			const composeInput = page.getByLabel("採購需求輸入");
			await expect(composeInput).toBeVisible();
			await expect(composeInput).toBeEnabled();
		},
	},
	{
		id: "buyer-order-detail",
		pattern: "/account/orders/[orderNo]",
		role: "buyer",
		url: `/account/orders/${ORDER_NO}`,
		pathname: `/account/orders/${ORDER_NO}`,
		mocks: [],
		setup: buyerOrderSetup(
			"ORDER_STATUS_SHIPPED",
			"ORDER_LINE_REVIEW_STATE_NOT_REVIEWABLE",
		),
		requiredRequests: [],
		async assertVisible(page) {
			await assertHeading(page, "訂單詳情");
			await assertText(page, new RegExp(ORDER_NO));
			await assertHeading(page, "商品（1）");
			await assertText(page, "路由測試青菜");
			await assertHeading(page, "配送資訊");
			await assertText(page, "路由測試收件人");
			await assertText(page, "臺北市中正區測試路1號");
		},
	},
	{
		id: "buyer-order-return",
		pattern: "/account/orders/[orderNo]/return",
		role: "buyer",
		url: `/account/orders/${ORDER_NO}/return`,
		pathname: `/account/orders/${ORDER_NO}/return`,
		mocks: [{ path: `/app/orders/${ORDER_NO}`, data: ORDER_FIXTURE }],
		requiredRequests: [{ method: "GET", path: `/app/orders/${ORDER_NO}` }],
		async assertVisible(page) {
			await assertHeading(page, "申請退換貨");
			await assertHeading(page, "訂單摘要");
			await assertText(page, "路由測試青菜");
		},
	},
	{
		id: "buyer-order-review",
		pattern: "/account/orders/[orderNo]/review",
		role: "buyer",
		url: `/account/orders/${ORDER_NO}/review`,
		pathname: `/account/orders/${ORDER_NO}/review`,
		mocks: [],
		setup: buyerOrderSetup(
			"ORDER_STATUS_COMPLETED",
			"ORDER_LINE_REVIEW_STATE_REVIEWABLE",
		),
		requiredRequests: [],
		async assertVisible(page) {
			await assertHeading(page, "評價商品");
			await assertText(page, "路由測試青菜");
			await expect(
				page.getByRole("radiogroup", { name: "評分" }),
			).toBeVisible();
		},
	},
	{
		id: "buyer-store-report-detail",
		pattern: "/account/reports/[id]",
		role: "buyer",
		url: "/account/reports/route-report-1",
		pathname: "/account/reports/route-report-1",
		mocks: [],
		requiredRequests: [],
		async assertVisible(page) {
			await assertHeading(page, "檢舉詳情");
			await assertText(page, "路由測試檢舉內容");
			await assertText(page, "審核中");
		},
	},
	{
		id: "buyer-wallet-detail",
		pattern: "/account/wallet/[sellerId]",
		role: "buyer",
		url: `/account/wallet/${SELLER_ID}?name=${encodeURIComponent("路由測試商店")}`,
		pathname: `/account/wallet/${SELLER_ID}`,
		mocks: [],
		async setup(page) {
			await page.route(
				/\/api\/connect\/hawkr\.buyer\.v1alpha1\.BuyerAppService\/ListSpendingRecords(?:\?|$)/,
				(route) =>
					fulfillConnect(route, {
						records: [
							{
								orderNumber: ORDER_NO,
								amount: { currencyCode: "TWD", units: "120" },
								refundedAmount: { currencyCode: "TWD", units: "0" },
								couponApplied: false,
								orderTime: "2026-01-01T00:00:00Z",
							},
						],
						nextPageToken: "",
						totalSpent: { currencyCode: "TWD", units: "120" },
						totalRefunded: { currencyCode: "TWD", units: "0" },
					}),
			);
		},
		requiredRequests: [],
		async assertVisible(page) {
			await assertHeading(page, "路由測試商店 · 會員卡");
			await assertText(page, `訂單 ${ORDER_NO}`);
			await assertText(page, "NT$ 120");
		},
	},
	{
		id: "seller-coupon-edit",
		pattern: "/seller-center/coupons/[id]/edit",
		role: "seller",
		url: `/seller-center/coupons/${COUPON_ID}/edit`,
		pathname: `/seller-center/coupons/${COUPON_ID}/edit`,
		mocks: [],
		async setup(page) {
			await page.route(couponMethod("GetCampaign"), (route) =>
				fulfillConnect(route, {
					campaign: {
						campaign: {
							id: COUPON_ID,
							title: "路由測試優惠券",
							storeId: SELLER_ID,
							cash: { amount: { currencyCode: "TWD", units: "50" } },
							thresholdAmount: { currencyCode: "TWD", units: "500" },
							targetType: "TARGET_TYPE_ALL",
							startTime: "2026-01-01T00:00:00Z",
							endTime: "2027-01-01T00:00:00Z",
						},
						status: "CAMPAIGN_STATUS_ACTIVE",
						totalIssueLimit: 100,
						issuedCount: 0,
						expired: false,
					},
					designatedBuyers: [],
					availableCount: 0,
					lockedCount: 0,
					redeemedCount: 0,
					voidedCount: 0,
				}),
			);
		},
		requiredRequests: [],
		async assertVisible(page) {
			await assertHeading(page, "檢視優惠券");
			const nameInput = page.getByLabel("優惠券名稱");
			await expect(nameInput).toHaveValue("路由測試優惠券");
			await expect(nameInput).toBeDisabled();
		},
	},
	{
		id: "seller-customer-detail",
		pattern: "/seller-center/customers/[buyerId]",
		role: "seller",
		url: `/seller-center/customers/${BUYER_ID}`,
		pathname: `/seller-center/customers/${BUYER_ID}`,
		mocks: [],
		async setup(page) {
			await page.route(crmMethod("GetCustomer"), (route) =>
				fulfillConnect(route, {
					customer: {
						buyerId: BUYER_ID,
						display: { nickname: "路由測試買家" },
						type: "CUSTOMER_TYPE_NORMAL",
						totalSpent: { currencyCode: "TWD", units: "0" },
						orderCount: 0,
						tags: [],
					},
				}),
			);
			await page.route(crmMethod("ListTags"), (route) =>
				fulfillConnect(route, { tags: [] }),
			);
		},
		requiredRequests: [],
		async assertVisible(page) {
			await assertHeading(page, "客戶詳情");
			await assertText(page, "路由測試買家");
			await assertHeading(page, "購買紀錄");
			await assertText(page, "尚無購買紀錄");
		},
	},
	{
		id: "seller-shipping-profile-edit",
		pattern: "/seller-center/me/shipping/[profileId]",
		role: "seller",
		url: `/seller-center/me/shipping/${SHIPPING_PROFILE_ID}`,
		pathname: `/seller-center/me/shipping/${SHIPPING_PROFILE_ID}`,
		mocks: [],
		async setup(page) {
			const profile = {
				profileId: SHIPPING_PROFILE_ID,
				name: "路由測試運送設定檔",
				isDefault: true,
				etag: "1",
				productCount: 0,
				handlingDays: 3,
				zones: [
					{
						name: "台灣",
						isRestOfWorld: false,
						members: [
							{ regionCode: "TW", administrativeArea: "", locality: "" },
						],
						rates: [
							{
								optionId: "1",
								kind: "SHIPPING_RATE_KIND_FLAT",
								amount: { currencyCode: "TWD", units: "60" },
								transitDaysMin: 1,
								transitDaysMax: 3,
							},
						],
					},
				],
			};
			await page.route(GET_MY_SHIPPING_PROFILE_URL, (route) =>
				fulfillConnect(route, { profile }),
			);
			await page.route(LIST_MY_SHIPPING_PROFILES_URL, (route) =>
				fulfillConnect(route, { profiles: [profile] }),
			);
			await page.route(LIST_MY_SHIPPING_OPTIONS_URL, (route) =>
				fulfillConnect(route, {
					options: [
						{ optionId: "1", name: "標準運費", etag: "1", zoneCount: 1 },
					],
				}),
			);
			await page.route(LIST_SHIPPING_ZONE_TEMPLATES_URL, (route) =>
				fulfillConnect(route, { templates: [] }),
			);
		},
		requiredRequests: [],
		async assertVisible(page) {
			await assertHeading(page, "路由測試運送設定檔");
			await assertText(page, "台灣");
			await assertText(page, "標準運費　每筆訂單 NT$ 60 · 1–3 天");
		},
	},
	{
		id: "seller-message-thread",
		pattern: "/seller-center/messages/[targetId]",
		role: "seller",
		url: `/seller-center/messages/${BUYER_ID}`,
		pathname: `/seller-center/messages/${BUYER_ID}`,
		mocks: [],
		setup: chatSetup("store", BUYER_ID, "路由測試買家"),
		requiredRequests: [],
		async assertVisible(page) {
			const thread = page.getByRole("region", { name: "對話內容" });
			await expect(thread).toBeVisible();
			await expect(
				thread.getByText("路由測試買家", { exact: true }).first(),
			).toBeVisible();
			await expect(
				thread.getByText("這裡是與路由測試買家對話的起點。", {
					exact: true,
				}),
			).toBeVisible();
		},
	},
	{
		id: "seller-order-detail",
		pattern: "/seller-center/orders/[orderNo]",
		role: "seller",
		url: `/seller-center/orders/${ORDER_NO}`,
		pathname: `/seller-center/orders/${ORDER_NO}`,
		mocks: [],
		setup: sellerOrderSetup,
		requiredRequests: [],
		async assertVisible(page) {
			await assertHeading(page, `訂單 #${ORDER_NO}`);
			await assertHeading(page, "商品（1）");
			await assertText(page, "路由測試青菜");
			await assertText(page, "路由測試收件人");
		},
	},
	{
		id: "seller-post-edit",
		pattern: "/seller-center/posts/[id]/edit",
		role: "seller",
		url: `/seller-center/posts/${POST_ID}/edit`,
		pathname: `/seller-center/posts/${POST_ID}/edit`,
		mocks: [],
		async setup(page) {
			await page.route(
				/\/api\/connect\/hawkr\.catalog\.v1alpha1\.SellerCatalogAppService\/ListMyProducts(?:\?|$)/,
				(route) => fulfillConnect(route, { products: [], nextPageToken: "" }),
			);
			await page.route(socialMethod("SocialAppService", "GetMyPost"), (route) =>
				fulfillConnect(route, {
					post: {
						id: POST_ID,
						body: "路由測試貼文內容",
						status: "POST_STATUS_PUBLISHED",
						etag: "1",
					},
				}),
			);
		},
		requiredRequests: [],
		async assertVisible(page) {
			await assertHeading(page, "編輯貼文");
			await expect(page.getByLabel("貼文內容")).toHaveValue("路由測試貼文內容");
		},
	},
	{
		id: "seller-product-edit",
		pattern: "/seller-center/products/[id]/edit",
		role: "seller",
		url: `/seller-center/products/${PRODUCT_ID}/edit`,
		pathname: `/seller-center/products/${PRODUCT_ID}/edit`,
		mocks: [],
		async setup(page) {
			await page.route(
				/\/api\/connect\/hawkr\.catalog\.v1alpha1\.SellerCatalogAppService\/GetMyProduct(?:\?|$)/,
				(route) =>
					fulfillConnect(route, {
						product: {
							id: PRODUCT_ID,
							title: "路由測試青菜",
							categoryId: "leaf-1",
							status: "PRODUCT_STATUS_DRAFT",
							etag: "etag-1",
							axes: [],
							skus: [
								{
									id: "sku-1",
									price: { currencyCode: "TWD", units: "120" },
									stockQty: 10,
								},
							],
						},
					}),
			);
		},
		requiredRequests: [],
		async assertVisible(page) {
			await assertHeading(page, "編輯商品");
			await expect(page.locator("form.product-editor-form")).toBeVisible();
			await expect(page.getByLabel(/商品名稱/)).toHaveValue("路由測試青菜");
		},
	},
	{
		id: "seller-rfq-detail",
		pattern: "/seller-center/rfqs/[publicationId]",
		role: "seller",
		url: `/seller-center/rfqs/${PUBLICATION_ID}`,
		pathname: `/seller-center/rfqs/${PUBLICATION_ID}`,
		mocks: [],
		async setup(page) {
			await page.route(
				/\/api\/connect\/hawkr\.procurement\.v1alpha1\.SellerProcurementAppService\/GetSellerPublication(?:\?|$)/,
				(route) =>
					fulfillConnect(route, {
						publication: {
							publicationId: PUBLICATION_ID,
							publicationVersion: "1",
							sellerFacingPayloadHash: "hash-1",
						},
						sellerFacingPayload: {
							item: "路由測試帆布袋",
							quantity: 50,
							unit: "UNIT_PIECE",
						},
					}),
			);
		},
		requiredRequests: [],
		async assertVisible(page) {
			await assertHeading(page, "路由測試帆布袋");
			await expect(page.getByLabel("貨款")).toBeVisible();
		},
	},
];

const ERROR_SHELL =
	/Application error|Internal Server Error|NEXT_NOT_FOUND|This page could not be found|糟糕，火箭偏離了航道|暫時迷航|這頁不在貨架上|找不到訂單|找不到售後案件|載入動態失敗/i;

function apiPath(url: string): string | null {
	try {
		const pathname = new URL(url).pathname;
		const marker = "/api/v1";
		const index = pathname.indexOf(marker);
		return index >= 0 ? pathname.slice(index + marker.length) || "/" : null;
	} catch {
		return null;
	}
}

function queryMatches(url: string, expected?: Record<string, string>): boolean {
	if (!expected) return true;
	const params = new URL(url).searchParams;
	return Object.entries(expected).every(
		([key, value]) => params.get(key) === value,
	);
}

function requestMatches(seen: SeenRequest, expected: RequiredRequest): boolean {
	return (
		seen.method === expected.method &&
		seen.path === expected.path &&
		queryMatches(seen.url, expected.query)
	);
}

function recordApiRequests(page: Page): SeenRequest[] {
	const seen: SeenRequest[] = [];
	page.on("request", (request: Request) => {
		const path = apiPath(request.url());
		if (!path) return;
		seen.push({ method: request.method(), path, url: request.url() });
	});
	return seen;
}

async function installApiMocks(page: Page, mocks: readonly ApiMock[]) {
	await page.route("**/api/v1/**", async (route: Route) => {
		const request = route.request();
		const path = apiPath(request.url());
		const match = mocks.find(
			(candidate) =>
				candidate.path === path &&
				(candidate.method ?? "GET") === request.method(),
		);
		if (!match) {
			await route.fallback();
			return;
		}
		await route.fulfill({
			status: 200,
			contentType: "application/json",
			body: JSON.stringify({ code: 0, data: match.data }),
		});
	});
}

async function prepareAuthenticatedPage(
	page: Page,
	baseURL: string,
	role: UserRole,
	mocks: readonly ApiMock[],
) {
	await page.route("**/api/v1/**", (route) =>
		route.fulfill({
			status: 200,
			contentType: "application/json",
			body: JSON.stringify({ code: 0, data: {} }),
		}),
	);
	await setupGatewayMocks(page, {
		identity: {
			accountId: role === "buyer" ? String(BUYER_ACCOUNT_ID) : SELLER_ID,
			roles: role === "buyer" ? ["buyer"] : ["seller"],
		},
		session: "identity",
	});
	await mockMyStore(page, SELLER_STORE);
	await mockMyKyc(page, { status: "APPROVED" });
	await installApiMocks(page, mocks);

	await page
		.context()
		.addCookies([{ name: "hk_session", value: "opaque", url: baseURL }]);
	await page.addInitScript(
		([roleKey, loaderKey, activeRole]) => {
			localStorage.setItem(roleKey, activeRole);
			sessionStorage.setItem(loaderKey, "1");
		},
		[ACTIVE_ROLE_KEY, LOADER_KEY, role] as const,
	);
}

function attachRuntimeMonitors(page: Page, baseURL: string): string[] {
	const issues: string[] = [];
	const appOrigin = new URL(baseURL).origin;
	const isOwnedRequest = (url: string) => {
		try {
			const parsed = new URL(url);
			return parsed.origin === appOrigin || apiPath(url) !== null;
		} catch {
			return false;
		}
	};

	captureHydrationDiagnostics(page);
	page.on("pageerror", (error) => {
		issues.push(`pageerror: ${error.message}`);
	});
	page.on("console", (message) => {
		if (
			message.type() === "error" &&
			!isKnownNonEnforcingConsoleError(message.text())
		) {
			issues.push(`console.error: ${message.text()}`);
		}
	});
	page.on("requestfailed", (request) => {
		const failure = request.failure()?.errorText ?? "unknown failure";
		if (/net::ERR_ABORTED|cancelled/i.test(failure)) {
			return;
		}
		if (isOwnedRequest(request.url())) {
			issues.push(
				`requestfailed: ${request.method()} ${request.url()} (${failure})`,
			);
		}
	});
	page.on("response", (response) => {
		if (response.status() < 400 || !isOwnedRequest(response.url())) return;
		issues.push(
			`HTTP ${response.status()} ${response.request().method()} ${response.url()}`,
		);
	});
	return issues;
}

async function assertNoInvalidInternalLinks(page: Page, route: string) {
	const invalid = await page.locator("a[href]").evaluateAll((anchors) => {
		const failures: string[] = [];
		for (const anchor of anchors) {
			const href = anchor.getAttribute("href")?.trim() ?? "";
			if (/^(?:javascript|data|vbscript):/i.test(href)) {
				failures.push(href);
				continue;
			}
			if (!href.startsWith("/") || href.startsWith("//")) continue;
			if (
				/\[[^\]]+\]/.test(href) ||
				/(^|[/=?&])(undefined|null)(?=$|[/#?&=])/i.test(href)
			) {
				failures.push(href);
			}
		}
		return [...new Set(failures)].sort();
	});
	expect(invalid, `${route} rendered invalid internal links`).toEqual([]);
}

async function assertRequiredRequests(
	seen: SeenRequest[],
	routeCase: DynamicRouteCase,
) {
	await expect
		.poll(
			() =>
				routeCase.requiredRequests.filter(
					(required) =>
						!seen.some((request) => requestMatches(request, required)),
				),
			{
				message: `${routeCase.url} did not consume every route-specific API fixture`,
				timeout: 10_000,
			},
		)
		.toEqual([]);
}

async function runDynamicRouteSmoke(
	page: Page,
	baseURL: string,
	routeCase: DynamicRouteCase,
) {
	const seen = recordApiRequests(page);
	const runtimeIssues = attachRuntimeMonitors(page, baseURL);
	await prepareAuthenticatedPage(
		page,
		baseURL,
		routeCase.role,
		routeCase.mocks,
	);
	await routeCase.setup?.(page);

	const response = await gotoStreamed(page, routeCase.url, {
		timeout: 25_000,
	});
	expect(
		response,
		`${routeCase.url} returned no document response`,
	).toBeTruthy();
	expect(
		response?.status() ?? 0,
		`${routeCase.url} document response must be successful`,
	).toBeLessThan(400);

	await expect(
		page.locator('[data-auth-status]:not([data-auth-status="unknown"])'),
		`${routeCase.url} never resolved its authenticated session status`,
	).toBeAttached({ timeout: 15_000 });
	await expect
		.poll(() => new URL(page.url()).pathname, {
			message: `${routeCase.url} redirected away from its dynamic route`,
		})
		.toBe(routeCase.pathname);

	await routeCase.assertVisible(page);
	await assertRequiredRequests(seen, routeCase);
	await assertNoResidualLoading(page, routeCase.url);
	await assertNoInvalidInternalLinks(page, routeCase.url);

	await page.waitForTimeout(350);
	const mainText = await page.locator("main").allInnerTexts();
	expect(
		mainText.join("\n"),
		`${routeCase.url} rendered an error shell`,
	).not.toMatch(ERROR_SHELL);
	expect(
		runtimeIssues,
		`${routeCase.url} emitted runtime/network failures`,
	).toEqual([]);
}

test.describe("authenticated protected dynamic route smoke", {
	tag: ["@ui"],
}, () => {
	test.skip(
		({ browserName, isMobile }) =>
			browserName !== "chromium" || Boolean(isMobile),
		"the complete dynamic inventory runs once in desktop Chromium",
	);

	test("browser-mockable protected dynamic inventory stays complete", () => {
		const expected = DYNAMIC_ROUTE_CATALOG.filter(
			(entry) =>
				entry.access !== "public" &&
				entry.access !== "delegated" &&
				entry.access !== "account",
		).map(({ access, pattern }) => ({ role: access, pattern }));
		const covered = ROUTE_CASES.map(({ role, pattern }) => ({ role, pattern }));
		expect(covered).toHaveLength(17);
		expect(covered).toEqual(expected);
	});

	for (const routeCase of ROUTE_CASES) {
		test(`${routeCase.role} ${routeCase.pathname} renders with deterministic data`, async ({
			page,
			baseURL,
		}) => {
			test.setTimeout(45_000);
			await runDynamicRouteSmoke(
				page,
				baseURL ?? "http://localhost:3000",
				routeCase,
			);
		});
	}
});

const MOBILE_CANARY_IDS = new Set([
	"buyer-procurement-assistant-demo",
	"buyer-order-detail",
	"seller-product-edit",
]);

test.describe("protected dynamic mobile canaries", { tag: ["@ui"] }, () => {
	test.skip(
		({ browserName, isMobile }) => browserName !== "chromium" || !isMobile,
		"mobile canaries only run in the mobile Chromium project",
	);

	for (const routeCase of ROUTE_CASES.filter(({ id }) =>
		MOBILE_CANARY_IDS.has(id),
	)) {
		test(`${routeCase.role} ${routeCase.pathname} renders on mobile`, async ({
			page,
			baseURL,
		}) => {
			test.setTimeout(45_000);
			await runDynamicRouteSmoke(
				page,
				baseURL ?? "http://localhost:3000",
				routeCase,
			);
		});
	}
});
