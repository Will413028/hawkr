import assert from "node:assert/strict";
import test from "node:test";
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import {
	Code,
	ConnectError,
	createRouterTransport,
	type Transport,
} from "@connectrpc/connect";
import {
	ErrorInfoSchema,
	LocalizedMessageSchema,
} from "@hawkr/api/gen/google/rpc/error_details_pb";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import {
	AdminOrderListItemSchema,
	AdminOrderSchema,
	GetOrderResponseSchema,
	OrderingAdminService,
	RecipientRevealReason,
} from "@hawkr/api/gen/hawkr/admin/ordering/v1alpha1/ordering_pb";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { ErrorReason } from "@hawkr/api/gen/hawkr/common/v1alpha1/error_reason_pb";
import { Unit } from "@hawkr/api/gen/hawkr/common/v1alpha1/unit_pb";
import {
	AfterSaleEvidenceRole,
	Carrier,
	OrderCancellationReason,
	OrderCancellationRole,
	OrderRefundState,
	OrderSource,
	OrderStatus,
	ReturnReason,
	ReturnRequestStatus,
} from "@hawkr/api/gen/hawkr/ordering/v1alpha1/ordering_pb";
import {
	PaymentMovementKind,
	PaymentMovementStatus,
	PaymentRefundStatus,
} from "@hawkr/api/gen/hawkr/payment/v1alpha1/payment_pb";
import { KYCStatus } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	bodyText,
	buttonByText,
	byId,
	click,
	clickElement,
	dom,
	mount,
	navigation,
	React,
	requireFromTest,
	setValue,
	until,
} from "./fixtures/dom-harness";
import {
	accountReferencesById,
	storesById,
} from "./fixtures/reference-handlers";
import { ts, withMessage } from "./fixtures/report-fixtures";

const h = React.createElement;
const { useState } = requireFromTest("react") as typeof import("react");
const ListPage = requireFromTest("../src/app/admin/transactions/page")
	.default as unknown;
const DetailPage = requireFromTest(
	"../src/app/admin/transactions/[orderNo]/page",
).default as unknown;
const MerchantPage = requireFromTest("../src/app/admin/merchants/[id]/page")
	.default as unknown;
const { ToastProvider } = requireFromTest("../src/components/UI/Toast") as {
	ToastProvider: unknown;
};

const doc = () => dom.window.document;
const AT = new Date("2026-12-20T02:00:00Z");
const money = (units: number) => ({
	currencyCode: "TWD",
	units: BigInt(units),
});

type Search = {
	orderNo: string;
	buyerId: string;
	storeId: string;
	statuses: OrderStatus[];
	pageSize: number;
	pageToken: string;
};

function item(
	orderNo: string,
	patch: MessageInitShape<typeof AdminOrderListItemSchema> = {},
) {
	return create(AdminOrderListItemSchema, {
		orderNo,
		status: OrderStatus.PAID,
		source: OrderSource.CATALOG,
		buyer: { buyerId: "b-1", displayName: "王小明" },
		store: { id: "s-1", name: "甲店" },
		payableAmount: money(660),
		placedAt: ts(AT),
		...patch,
	} as never);
}

function listTransport(handler: (req: Search) => unknown): Transport {
	return createRouterTransport(({ service }) => {
		service(OrderingAdminService, {
			searchOrders: (req: Search) => handler(req),
		} as never);
		service(SellerAdminService, { batchGetStores: storesById } as never);
		service(IdentityAdminService, {
			batchGetAccountReferences: accountReferencesById,
		} as never);
	});
}

const rowOrderNos = () =>
	[...doc().querySelectorAll("tbody tr td:first-child .cell-main")].map(
		(el) => el.textContent,
	);

async function openList(handler: (req: Search) => unknown, search = "") {
	navigation.search = search;
	const m = mount(h(ListPage), listTransport(handler));
	await m.render();
	return m;
}

test("列表：網址參數帶進查詢，欄位顯示狀態、來源與已刪除買家", async () => {
	const requests: Search[] = [];
	await openList((req) => {
		requests.push(req);
		return {
			orders: [
				item("O1", {
					source: OrderSource.QUOTE,
					buyer: { buyerId: "b-1", displayName: "王小明", deleted: true },
				}),
			],
		};
	}, "order_no=O1&status=SHIPPED&buyer_id=b-1&store_id=s-1");
	const [req] = requests;
	assert.equal(req.orderNo, "O1");
	assert.equal(req.buyerId, "b-1");
	assert.equal(req.storeId, "s-1");
	assert.deepEqual(req.statuses, [OrderStatus.SHIPPED]);
	assert.equal(req.pageToken, "");
	const text = bodyText();
	for (const expected of [
		"詢價",
		"待出貨",
		"已刪除",
		"甲店",
		"買家：名稱b-1",
		"商店：名稱s-1",
	]) {
		assert.ok(text.includes(expected), expected);
	}
	assert.equal(
		doc()
			.querySelector('tbody a[href^="/admin/transactions/"]')
			?.getAttribute("href"),
		"/admin/transactions/O1",
	);
	assert.ok(!buttonByText("載入更多"));
});

test("列表：篩選操作寫回網址並重新查詢，標籤可移除", async () => {
	const requests: Search[] = [];
	await openList((req) => {
		requests.push(req);
		return { orders: [] };
	}, "buyer_id=b-1&store_id=s-1");
	assert.ok(bodyText().includes("尚無訂單"));

	await click("已完成");
	await until(() => requests.length === 2, "狀態篩選查詢");
	assert.equal(
		navigation.replaced.at(-1),
		"/admin/transactions?status=COMPLETED&buyer_id=b-1&store_id=s-1",
	);
	assert.deepEqual(requests[1].statuses, [OrderStatus.COMPLETED]);

	const input = doc().querySelector('input[type="search"]') as HTMLInputElement;
	await React.act(async () => setValue(input, "  O9  "));
	await React.act(async () => {
		input
			.closest("form")
			?.dispatchEvent(
				new dom.window.Event("submit", { bubbles: true, cancelable: true }),
			);
	});
	await until(() => requests.length === 3, "編號查詢");
	assert.equal(requests[2].orderNo, "O9");
	assert.equal(
		navigation.replaced.at(-1),
		"/admin/transactions?order_no=O9&status=COMPLETED&buyer_id=b-1&store_id=s-1",
	);

	const chip = doc().querySelector('[aria-label="移除買家篩選"]') as Element;
	await clickElement(chip);
	await until(() => requests.length === 4, "移除買家後查詢");
	assert.equal(requests[3].buyerId, "");
	assert.equal(requests[3].storeId, "s-1");
	assert.equal(
		navigation.replaced.at(-1),
		"/admin/transactions?order_no=O9&status=COMPLETED&store_id=s-1",
	);

	await click("全部");
	await until(() => requests.length === 5, "全部");
	assert.deepEqual(requests[4].statuses, []);
});

test("列表：載入更多依游標接續，不重複不遺漏；換篩選回第一頁", async () => {
	const requests: Search[] = [];
	const pages: Record<string, unknown> = {
		"": { orders: [item("O1"), item("O2")], nextPageToken: "p2" },
		p2: { orders: [item("O3"), item("O4")], nextPageToken: "p3" },
		p3: { orders: [item("O5")] },
	};
	await openList((req) => {
		requests.push(req);
		return pages[req.pageToken];
	});
	assert.deepEqual(rowOrderNos(), ["O1", "O2"]);
	await click("載入更多");
	await until(() => rowOrderNos().length === 4, "第二頁");
	await click("載入更多");
	await until(() => rowOrderNos().length === 5, "第三頁");
	assert.deepEqual(rowOrderNos(), ["O1", "O2", "O3", "O4", "O5"]);
	assert.deepEqual(
		requests.map((r) => r.pageToken),
		["", "p2", "p3"],
	);
	assert.ok(!buttonByText("載入更多"));

	await click("待付款");
	await until(() => requests.length === 4, "換篩選");
	assert.equal(requests[3].pageToken, "");
	await until(() => rowOrderNos().length === 2, "回第一頁");

	await click("全部");
	await until(() => requests.length === 5, "換回原篩選");
	await until(() => rowOrderNos().length === 2, "換回原篩選仍從第一頁開始");
	assert.equal(requests[4].pageToken, "");
});

test("列表：刷新只留第一頁", async () => {
	const requests: Search[] = [];
	await openList((req) => {
		requests.push(req);
		return req.pageToken
			? { orders: [item("O2")] }
			: { orders: [item("O1")], nextPageToken: "p2" };
	});
	await click("載入更多");
	await until(() => rowOrderNos().length === 2, "第二頁");
	await click("刷新");
	await until(() => requests.length === 3, "刷新查詢");
	await until(() => rowOrderNos().length === 1, "只剩第一頁");
	assert.equal(requests[2].pageToken, "");
});

test("列表：失敗顯示伺服器句子並可重試；後續頁失敗保留已載入的列", async () => {
	let firstCalls = 0;
	let secondCalls = 0;
	await openList((req) => {
		if (req.pageToken === "") {
			firstCalls += 1;
			if (firstCalls === 1) throw withMessage(Code.Internal, "讀取壞了");
			return { orders: [item("O1")], nextPageToken: "p2" };
		}
		secondCalls += 1;
		if (secondCalls === 1) throw withMessage(Code.Internal, "第二頁壞了");
		return { orders: [item("O2")] };
	});
	assert.ok(bodyText().includes("讀取壞了"));
	await click("重試");
	await until(() => rowOrderNos().length === 1, "重試成功");
	await click("載入更多");
	await until(() => bodyText().includes("第二頁壞了"), "第二頁失敗");
	assert.deepEqual(rowOrderNos(), ["O1"]);
	await click("重試");
	await until(() => rowOrderNos().length === 2, "第二頁重試");
});

function order(patch: MessageInitShape<typeof AdminOrderSchema> = {}) {
	return create(AdminOrderSchema, {
		orderNo: "O1",
		status: OrderStatus.PAID,
		source: OrderSource.CATALOG,
		buyer: { buyerId: "b-1", displayName: "王小明" },
		store: { id: "s-1", name: "甲店", storeCode: "AAA" },
		lines: [
			{
				id: "l-1",
				productId: "p-1",
				productTitle: "高麗菜",
				skuName: "一顆",
				quantity: 2,
				unitPrice: money(300),
				lineTotal: money(600),
			},
		],
		amounts: {
			itemsSubtotal: money(600),
			shippingFee: money(120),
			discountAmount: money(50),
			payableAmount: money(670),
		},
		recipient: {
			name: "王***明",
			phone: "***-678",
			address: {
				regionCode: "TW",
				administrativeArea: "63000",
				locality: "63000030",
			},
		},
		shippingOptionName: "標準",
		handlingDays: 2,
		timeline: { placedAt: ts(AT) },
		...patch,
	} as never);
}

type Reveal = {
	orderNo: string;
	reason: RecipientRevealReason;
	caseReference: string;
};

type ReturnReveal = {
	returnRequestId: string;
	reason: RecipientRevealReason;
	caseReference: string;
};

function detailTransport(handlers: {
	getOrder: () => unknown;
	reveal?: (req: Reveal) => unknown;
	revealReturn?: (req: ReturnReveal) => unknown;
}): Transport {
	return createRouterTransport(({ service }) => {
		service(OrderingAdminService, {
			getOrder: handlers.getOrder,
			revealRecipientContact: handlers.reveal,
			revealReturnDetails: handlers.revealReturn,
		} as never);
	});
}

const response = (
	patch: MessageInitShape<typeof GetOrderResponseSchema> = {},
) => create(GetOrderResponseSchema, { order: order(), ...patch } as never);

async function openDetail(handlers: Parameters<typeof detailTransport>[0]) {
	navigation.params = { orderNo: "O1" };
	const m = mount(h(DetailPage), detailTransport(handlers));
	await m.render();
	return m;
}

test("詳情：待出貨、沒有出貨取消退款售後時顯示各自的空狀態，收件資料原樣遮罩", async () => {
	await openDetail({ getOrder: () => response() });
	const text = bodyText();
	for (const expected of [
		"待出貨",
		"來源：商品",
		"王***明",
		"***-678",
		"臺北市大安區",
		"已隱藏",
		"尚未出貨",
		"沒有退款或轉帳紀錄",
		"沒有售後紀錄",
		"下單時間",
		"標準",
	]) {
		assert.ok(text.includes(expected), expected);
	}
	assert.ok(!text.includes("取消角色"));
	assert.ok(!text.includes("付款時間"));
	assert.ok(doc().querySelector('a[href="/admin/products/p-1"]'));
	assert.ok(doc().querySelector('a[href="/admin/transactions?buyer_id=b-1"]'));
	assert.ok(doc().querySelector('a[href="/admin/transactions?store_id=s-1"]'));
});

test("詳情：詢價訂單沒有商品連結，顯示數量與單位，買家已刪除有標記", async () => {
	await openDetail({
		getOrder: () =>
			response({
				order: order({
					source: OrderSource.QUOTE,
					buyer: { buyerId: "b-1", displayName: "王小明", deleted: true },
					lines: [
						{
							id: "l-1",
							productId: "p-1",
							productTitle: "有機米",
							quantity: 3,
							unit: Unit.KILOGRAM,
							lineTotal: money(300),
						},
					],
				}),
			}),
	});
	const text = bodyText();
	assert.ok(text.includes("來源：詢價"));
	assert.ok(text.includes("—3 公斤"));
	assert.ok(text.includes("已刪除"));
	assert.ok(!doc().querySelector('a[href^="/admin/products/"]'));
});

test("詳情：出貨、取消、退款、轉帳與售後逐一顯示", async () => {
	await openDetail({
		getOrder: () =>
			response({
				order: order({
					status: OrderStatus.CANCELLED,
					shipments: [
						{
							carrier: Carrier.OTHER,
							carrierName: "地方貨運",
							trackingNo: "T-77",
							shippedAt: ts(AT),
						},
					],
					cancellation: {
						role: OrderCancellationRole.SYSTEM,
						reason: OrderCancellationReason.PAYMENT_TIMEOUT,
						cancelledAt: ts(AT),
					},
				}),
				refunds: [
					{
						id: "r-1",
						amount: money(70),
						status: PaymentRefundStatus.NEEDS_ACTION,
						failureReason: "bank_rejected",
					},
				],
				movements: [
					{
						id: "m-1",
						kind: PaymentMovementKind.TRANSFER,
						amount: money(80),
						status: PaymentMovementStatus.SUCCEEDED,
					},
				],
				returnRequests: [{ id: "rr-1", description: "壓壞了" }],
				notReceivedReports: [{ id: "nr-1", description: "沒收到貨" }],
			}),
	});
	const text = bodyText();
	for (const expected of [
		"已取消",
		"地方貨運",
		"T-77",
		"系統",
		"逾時未付款",
		"bank_rejected",
		"轉帳",
		"NT$ 80",
		"壓壞了",
		"沒收到貨",
		"未收到",
		"退貨",
	]) {
		assert.ok(text.includes(expected), expected);
	}
	assert.ok(!text.includes("沒有售後紀錄"));
	assert.ok(!text.includes("沒有退款或轉帳紀錄"));
});

test("詳情：只有未收到回報時不顯示售後空狀態", async () => {
	await openDetail({
		getOrder: () =>
			response({
				notReceivedReports: [{ id: "nr-1", description: "沒收到貨" }],
			}),
	});
	assert.ok(bodyText().includes("沒收到貨"));
	assert.ok(!bodyText().includes("沒有售後紀錄"));
});

test("詳情：售後顯示期限逾期、退款狀態、異常清單連結與賣家主動退款", async () => {
	await openDetail({
		getOrder: () =>
			response({
				returnRequests: [
					{
						id: "rr-1",
						status: ReturnRequestStatus.REQUESTED,
						reason: ReturnReason.DEFECTIVE,
						respondDueAt: ts(new Date("2020-01-01T00:00:00Z")),
					},
					{
						id: "rr-2",
						status: ReturnRequestStatus.RECEIVED,
						refundAmount: money(40),
						refund: { state: OrderRefundState.NOT_COMPLETED },
						shortRefundReason: "少了配件",
					},
				],
				sellerRefunds: [
					{
						id: "sr-1",
						amount: money(5),
						reason: "少一件",
						refund: { state: OrderRefundState.IN_PROGRESS },
					},
				],
			}),
	});
	const text = bodyText();
	for (const expected of [
		"商品有瑕疵或損壞",
		"已逾期（等待系統處理）",
		"退款異常，待人工處理",
		"少了配件",
		"賣家主動退款",
		"少一件",
		"退款處理中",
	]) {
		assert.ok(text.includes(expected), expected);
	}
	assert.equal(text.split("已逾期（等待系統處理）").length, 2);
	assert.ok(
		doc().querySelector('a[href="/admin/anomalies?tab=refunds&order_no=O1"]'),
	);
});

test("揭露退貨資料：理由必選，成功後才顯示地址與照片", async () => {
	const requests: ReturnReveal[] = [];
	const address = (receiverPhone: string) => ({
		receiverName: "收件人",
		receiverPhone,
		address: { regionCode: "TW" },
	});
	await openDetail({
		getOrder: () =>
			response({
				returnRequests: [
					{
						id: "rr-1",
						status: ReturnRequestStatus.APPROVED,
						returnAddress: address("***-678"),
						buyerEvidenceCount: 1,
					},
				],
			}),
		revealReturn: (req) => {
			requests.push(req);
			return {
				returnAddress: address("0912345678"),
				evidence: [
					{
						id: "e-1",
						role: AfterSaleEvidenceRole.BUYER_CLAIM,
						url: "/api/files/admin/ordering/after_sale_evidence/e-1",
					},
				],
			};
		},
	});
	const photo = () =>
		doc().querySelector(
			'a[href="/api/bff/api/files/admin/ordering/after_sale_evidence/e-1"]',
		);
	assert.ok(bodyText().includes("買家 1 張、賣家 0 張"));
	assert.ok(!bodyText().includes("0912345678"));
	assert.equal(photo(), null);
	await click("查看完整寄回資料與照片");
	await submitDialog();
	assert.equal(requests.length, 0);
	await React.act(async () =>
		setValue(
			byId("return-reveal-reason"),
			String(RecipientRevealReason.LEGAL_REQUEST),
		),
	);
	await submitDialog();
	await until(() => bodyText().includes("0912345678"), "揭露完成");
	assert.equal(requests[0].returnRequestId, "rr-1");
	assert.equal(requests[0].reason, RecipientRevealReason.LEGAL_REQUEST);
	assert.ok(photo());
	assert.ok(!bodyText().includes("開啟退貨單"));
});

test("退貨單：揭露前只顯示有無與物流，揭露後才能開啟檔案", async () => {
	const href =
		'a[href="/api/bff/api/files/admin/ordering/after_sale_evidence/label-1"]';
	await openDetail({
		getOrder: () =>
			response({
				returnRequests: [
					{
						id: "rr-1",
						status: ReturnRequestStatus.APPROVED,
						hasReturnLabel: true,
						returnCarrier: Carrier.BLACK_CAT,
						returnTrackingNo: "LABEL-9",
					},
				],
			}),
		revealReturn: () => ({
			returnLabelUrl: "/api/files/admin/ordering/after_sale_evidence/label-1",
		}),
	});
	assert.ok(bodyText().includes("退貨單有"));
	assert.ok(bodyText().includes("LABEL-9"));
	assert.ok(bodyText().includes("買家 0 張、賣家 0 張"));
	assert.ok(doc().querySelector(href) === null);
	await click("查看完整寄回資料與照片");
	await React.act(async () =>
		setValue(
			byId("return-reveal-reason"),
			String(RecipientRevealReason.LEGAL_REQUEST),
		),
	);
	await submitDialog();
	await until(() => doc().querySelector(href) !== null, "揭露完成");
	assert.ok(bodyText().includes("開啟退貨單"));
});

test("詳情：找不到訂單沒有重試；其他失敗顯示伺服器句子並可重試", async () => {
	const m = await openDetail({
		getOrder: () => {
			throw new ConnectError("raw", Code.NotFound);
		},
	});
	assert.ok(bodyText().includes("找不到訂單"));
	assert.ok(!buttonByText("重試"));
	await m.unmount();

	let calls = 0;
	await openDetail({
		getOrder: () => {
			calls += 1;
			if (calls === 1) throw withMessage(Code.Internal, "詳情壞了");
			return response();
		},
	});
	assert.ok(bodyText().includes("詳情壞了"));
	await click("重試");
	await until(() => bodyText().includes("王***明"), "重試成功");
});

const FULL = {
	recipient: {
		name: "王小明",
		phone: "0912345678",
		address: {
			regionCode: "TW",
			postalCode: "106",
			administrativeArea: "63000",
			locality: "63000030",
			addressLines: ["信義路 1 號"],
		},
	},
	buyerNote: "請放管理室",
};
const SECRETS = ["王小明0", "0912345678", "信義路", "請放管理室"];

const hasSecret = (text: string) => SECRETS.some((s) => text.includes(s));

async function chooseReason(reason: RecipientRevealReason) {
	await React.act(async () =>
		setValue(byId("order-reveal-reason"), String(reason)),
	);
}

const submitDialog = () =>
	React.act(async () => {
		doc()
			.querySelector('[role="dialog"] form')
			?.dispatchEvent(
				new dom.window.Event("submit", { bubbles: true, cancelable: true }),
			);
	});

function Toggle() {
	const [shown, setShown] = useState(true);
	return h(
		"div",
		null,
		h("button", { type: "button", onClick: () => setShown((v) => !v) }, "切換"),
		shown ? h(DetailPage as never) : null,
	);
}

test("揭露：理由必選，未選時不送出", async () => {
	const requests: Reveal[] = [];
	await openDetail({
		getOrder: () => response(),
		reveal: (req) => {
			requests.push(req);
			return FULL;
		},
	});
	await click("查看完整資料");
	assert.equal(buttonByText("查看")?.disabled, true);
	await submitDialog();
	assert.equal(requests.length, 0);
	await chooseReason(RecipientRevealReason.DELIVERY_DISPUTE);
	assert.equal(buttonByText("查看")?.disabled, false);
});

test("揭露：成功顯示完整資料，不進快取、網址與 storage，離開再回來是遮罩", async () => {
	const requests: Reveal[] = [];
	navigation.params = { orderNo: "O1" };
	const m = mount(
		h(Toggle),
		detailTransport({
			getOrder: () => response(),
			reveal: (req) => {
				requests.push(req);
				return FULL;
			},
		}),
	);
	await m.render();
	await click("查看完整資料");
	await chooseReason(RecipientRevealReason.BUYER_COMPLAINT);
	await React.act(async () => setValue(byId("order-reveal-case"), " CS-1234 "));
	await click("查看");
	await until(() => bodyText().includes("0912345678"), "完整資料");

	assert.deepEqual(
		requests.map((r) => [r.orderNo, r.reason, r.caseReference]),
		[["O1", RecipientRevealReason.BUYER_COMPLAINT, "CS-1234"]],
	);
	const text = bodyText();
	for (const expected of [
		"王小明",
		"106 臺北市大安區信義路 1 號",
		"請放管理室",
	]) {
		assert.ok(text.includes(expected), expected);
	}
	assert.ok(!doc().querySelector('[role="dialog"]'));
	assert.ok(!buttonByText("查看完整資料"));

	const cached = JSON.stringify(
		m.queryClient
			.getQueryCache()
			.getAll()
			.map((q) => [q.queryKey, q.state.data]),
		(_key, value) => (typeof value === "bigint" ? String(value) : value),
	);
	assert.ok(cached.includes("王***明"));
	assert.ok(!hasSecret(cached), "query cache 有完整資料");
	assert.equal(m.queryClient.getMutationCache().getAll().length, 0);
	assert.equal(dom.window.localStorage.length, 0);
	assert.equal(dom.window.sessionStorage.length, 0);
	assert.deepEqual([...navigation.pushed, ...navigation.replaced], []);

	await click("切換");
	await click("切換");
	await until(() => bodyText().includes("***-678"), "回到詳情");
	assert.ok(!hasSecret(bodyText()));
	assert.ok(buttonByText("查看完整資料"));
});

test("揭露：關頁（pagehide）立刻遮回", async () => {
	await openDetail({ getOrder: () => response(), reveal: () => FULL });
	await click("查看完整資料");
	await chooseReason(RecipientRevealReason.LEGAL_REQUEST);
	await click("查看");
	await until(() => bodyText().includes("0912345678"), "完整資料");
	await React.act(async () => {
		dom.window.dispatchEvent(new dom.window.Event("pagehide"));
	});
	assert.ok(!hasSecret(bodyText()));
	assert.ok(bodyText().includes("***-678"));
});

for (const [name, code, sentence] of [
	["案件編號不合", Code.InvalidArgument, "案件編號格式不正確。"],
	["沒有權限", Code.PermissionDenied, "你沒有權限執行這個操作。"],
] as const) {
	test(`揭露：${name}時只顯示伺服器句子，不顯示任何資料，可再送`, async () => {
		let calls = 0;
		await openDetail({
			getOrder: () => response(),
			reveal: () => {
				calls += 1;
				if (calls === 1) throw withMessage(code, sentence);
				return FULL;
			},
		});
		await click("查看完整資料");
		await chooseReason(RecipientRevealReason.RISK_INVESTIGATION);
		await click("查看");
		await until(() => bodyText().includes(sentence), "失敗句子");
		assert.ok(!hasSecret(bodyText()));
		assert.ok(doc().querySelector('[role="dialog"]'));
		await click("查看");
		await until(() => bodyText().includes("0912345678"), "重試成功");
	});
}

test("商家頁歷史訂單：以店家 ID 查詢並連到訂單詳情", async () => {
	const requests: Search[] = [];
	navigation.params = { id: "s-1" };
	const m = mount(
		h(ToastProvider as never, null, h(MerchantPage as never)),
		createRouterTransport(({ service }) => {
			service(SellerAdminService, {
				getStore: () => ({
					store: { id: "s-1", accountId: "acc-9", storeName: "甲店" },
					kyc: { status: KYCStatus.KYC_STATUS_APPROVED },
				}),
			} as never);
			service(OrderingAdminService, {
				searchOrders: (req: Search) => {
					requests.push(req);
					return { orders: [item("O7")], nextPageToken: "p2" };
				},
			} as never);
		}),
	);
	await m.render({ settle: false });
	await until(() => !!buttonByText("歷史訂單"), "商家頁");
	assert.equal(requests.length, 0);
	await click("歷史訂單");
	await until(() => bodyText().includes("O7"), "訂單列");
	assert.equal(requests[0].storeId, "s-1");
	assert.equal(requests[0].pageSize, 50);
	assert.ok(doc().querySelector('a[href="/admin/transactions/O7"]'));
	assert.ok(
		doc().querySelector('a[href="/admin/transactions?store_id=s-1"]'),
		"還有更多訂單時要連到這家店的完整列表",
	);
});

const RECIPIENT_REMOVED = "收件資料已超過保存期限，已清除。";
const AFTER_SALE_REMOVED = "售後內容已超過保存期限，已清除。";

const clearedOrder = () =>
	order({
		status: OrderStatus.COMPLETED,
		recipient: { address: { regionCode: "TW", locality: "63000030" } },
		personalDataClearedAt: ts(AT),
	});

const clearedResponse = () =>
	response({
		order: clearedOrder(),
		returnRequests: [
			{
				id: "rr-1",
				status: ReturnRequestStatus.REJECTED,
				personalDataClearedAt: ts(AT),
			},
		],
		notReceivedReports: [{ id: "nr-1", personalDataClearedAt: ts(AT) }],
	});

const clearedError = () =>
	new ConnectError("raw", Code.FailedPrecondition, undefined, [
		{
			desc: ErrorInfoSchema,
			value: {
				domain: "hawkr",
				reason: ErrorReason[ErrorReason.ORDER_PERSONAL_DATA_CLEARED],
			},
		},
		{
			desc: LocalizedMessageSchema,
			value: { locale: "zh-TW", message: "伺服器：資料已清除" },
		},
	]);

test("詳情：已清除的訂單保留地區與說明，沒有收件欄位、售後欄位與揭露按鈕", async () => {
	await openDetail({ getOrder: clearedResponse });
	const text = bodyText();
	assert.ok(text.includes(RECIPIENT_REMOVED));
	assert.ok(text.includes("臺北市大安區"));
	assert.equal(text.split(AFTER_SALE_REMOVED).length, 2);
	for (const label of [
		"收件人",
		"電話",
		"買家備註",
		"說明",
		"退貨單",
		"證據照片",
	]) {
		assert.ok(
			![...doc().querySelectorAll("*")].some(
				(el) => el.childElementCount === 0 && el.textContent === label,
			),
			label,
		);
	}
	assert.ok(!buttonByText("查看完整資料"));
	assert.ok(!buttonByText("查看完整寄回資料與照片"));
});

test("詳情：未清除的訂單沒有清除說明", async () => {
	await openDetail({ getOrder: () => response() });
	assert.ok(!bodyText().includes(RECIPIENT_REMOVED));
	assert.ok(!bodyText().includes(AFTER_SALE_REMOVED));
	assert.ok(buttonByText("查看完整資料"));
});

test("揭露收件資料時才發現已清除：顯示伺服器句子並重新載入", async () => {
	let reads = 0;
	await openDetail({
		getOrder: () => {
			reads += 1;
			return reads === 1 ? response() : clearedResponse();
		},
		reveal: () => {
			throw clearedError();
		},
	});
	await click("查看完整資料");
	await chooseReason(RecipientRevealReason.DELIVERY_DISPUTE);
	await submitDialog();
	await until(() => bodyText().includes(RECIPIENT_REMOVED), "重新載入");
	assert.ok(bodyText().includes("伺服器：資料已清除"));
	assert.ok(!buttonByText("查看完整資料"));
});

test("揭露退貨資料時才發現已清除：顯示伺服器句子並重新載入", async () => {
	let reads = 0;
	await openDetail({
		getOrder: () => {
			reads += 1;
			return reads === 1
				? response({
						returnRequests: [
							{
								id: "rr-1",
								status: ReturnRequestStatus.APPROVED,
								buyerEvidenceCount: 1,
							},
						],
					})
				: clearedResponse();
		},
		revealReturn: () => {
			throw clearedError();
		},
	});
	await click("查看完整寄回資料與照片");
	await React.act(async () =>
		setValue(
			byId("return-reveal-reason"),
			String(RecipientRevealReason.LEGAL_REQUEST),
		),
	);
	await submitDialog();
	await until(() => bodyText().includes(AFTER_SALE_REMOVED), "重新載入");
	assert.ok(bodyText().includes("伺服器：資料已清除"));
	assert.ok(!buttonByText("查看完整寄回資料與照片"));
});

test("詳情：清除與否只看清除時間，有照片數也不提供揭露", async () => {
	await openDetail({
		getOrder: () =>
			response({
				order: clearedOrder(),
				returnRequests: [
					{
						id: "rr-1",
						status: ReturnRequestStatus.REJECTED,
						buyerEvidenceCount: 1,
						personalDataClearedAt: ts(AT),
					},
				],
			}),
	});
	assert.ok(!buttonByText("查看完整寄回資料與照片"));
});
