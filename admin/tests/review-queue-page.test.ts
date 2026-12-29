import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test, { mock } from "node:test";
import { create } from "@bufbuild/protobuf";
import {
	Code,
	ConnectError,
	createRouterTransport,
	type Transport,
} from "@connectrpc/connect";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import {
	ReviewQueueAdminService,
	type ReviewQueueItem,
	ReviewQueueItemKind,
	ReviewQueueItemSchema,
} from "@hawkr/api/gen/hawkr/admin/reviewqueue/v1alpha1/review_queue_pb";
import { DeadlineSchema } from "@hawkr/api/gen/hawkr/common/v1alpha1/deadline_pb";
import {
	bodyText,
	click,
	dom,
	mount,
	React,
	requireFromTest,
	setValue,
	until,
} from "./fixtures/dom-harness";
import { ts, withMessage } from "./fixtures/report-fixtures";

const NOW = new Date("2026-10-20T04:00:00Z");
const HOUR = 60 * 60 * 1000;
const DAY = 24 * HOUR;
const h = React.createElement;

const Page = requireFromTest("../src/app/admin/queue/page").default as unknown;
const {
	itemHref,
	QUEUE_KIND_TEXT,
	queueItemDescription,
	queueKindText,
	queueStoreText,
} = requireFromTest(
	"../src/app/admin/queue/queue-item",
) as typeof import("../src/app/admin/queue/queue-item");

type Init = Parameters<typeof create<typeof ReviewQueueItemSchema>>[1];
const upcoming = () =>
	create(DeadlineSchema, {
		startTime: ts(new Date(NOW.getTime() - DAY)),
		dueTime: ts(new Date(NOW.getTime() + 2 * DAY)),
	});
const overdue = () =>
	create(DeadlineSchema, {
		startTime: ts(new Date(NOW.getTime() - 5 * DAY)),
		dueTime: ts(new Date(NOW.getTime() - 3 * HOUR)),
	});
function item(patch: Init = {}): ReviewQueueItem {
	return create(ReviewQueueItemSchema, {
		kind: ReviewQueueItemKind.MODERATION_CASE,
		subject: { case: "moderationCaseId", value: "c-1" },
		storeId: "55",
		storeName: "阿里山農場",
		deadline: upcoming(),
		...patch,
	});
}

type Req = { kinds: ReviewQueueItemKind[]; pageToken: string };
function transportWith(
	handler: (req: Req) => unknown,
	stats: Record<string, number> = {},
): Transport {
	return createRouterTransport(({ service }) => {
		service(ModerationAdminService, {
			getSampleCorrectionStats: () => stats,
		} as never);
		service(ReviewQueueAdminService, { listReviewQueue: handler } as never);
	});
}

let current: { unmount: () => Promise<void> } | undefined;
async function open(transport: Transport) {
	await current?.unmount();
	const m = mount(h(Page), transport);
	current = m;
	await m.render();
	return m;
}
async function withNow<T>(run: () => Promise<T>): Promise<T> {
	mock.timers.enable({ apis: ["Date"], now: NOW });
	try {
		return await run();
	} finally {
		mock.timers.reset();
	}
}
const doc = () => dom.window.document;
const cells = () =>
	[...doc().querySelectorAll("tbody tr")].map((tr) =>
		[...tr.querySelectorAll("td")].map((td) => td.textContent),
	);

const ALL_KIND_VALUES = (
	Object.values(ReviewQueueItemKind).filter(
		(v) => typeof v === "number",
	) as ReviewQueueItemKind[]
).filter((v) => v !== ReviewQueueItemKind.UNSPECIFIED);

test("itemHref：逐種（含錨點）", () => {
	const cases: [Init, string | undefined][] = [
		[
			{
				kind: ReviewQueueItemKind.CASE_INQUIRY_OVERDUE,
				subject: {
					case: "caseInquiry",
					value: { caseId: "c1", inquiryId: "i1" },
				},
			},
			"/admin/moderation/cases/c1#inquiry-i1",
		],
		[
			{
				kind: ReviewQueueItemKind.AUTHORITY_ORDER,
				subject: { case: "authorityOrderId", value: "o1" },
			},
			"/admin/authority-orders/o1",
		],
		[
			{
				kind: ReviewQueueItemKind.AUTHORITY_TARGET_NOTICE,
				subject: {
					case: "authorityTarget",
					value: { orderId: "o1", position: 2, accountId: "9" },
				},
			},
			"/admin/authority-orders/o1#target-2",
		],
		[
			{
				kind: ReviewQueueItemKind.MEASURE_APPEAL,
				subject: {
					case: "measureRequest",
					value: { measureId: "m1", requestId: "q1" },
				},
			},
			"/admin/measures/m1",
		],
		[
			{
				kind: ReviewQueueItemKind.MEASURE_LIFT_REQUEST,
				subject: {
					case: "measureRequest",
					value: { measureId: "m2", requestId: "q2" },
				},
			},
			"/admin/measures/m2",
		],
		[
			{
				kind: ReviewQueueItemKind.MEASURE_REVIEW,
				subject: { case: "measureId", value: "m3" },
			},
			"/admin/measures/m3",
		],
		[
			{
				kind: ReviewQueueItemKind.KYC_APPLICATION,
				subject: {
					case: "kycApplication",
					value: { storeId: "55", applicationId: "a1" },
				},
			},
			"/admin/merchants/55#kyc",
		],
		[
			{
				kind: ReviewQueueItemKind.PAYMENT_ACCOUNT_CREATE_FAILED,
				subject: { case: "paymentAccount", value: { storeId: "57" } },
			},
			"/admin/merchants/57#payment-account",
		],
		[
			{
				kind: ReviewQueueItemKind.SHARED_BANK_ACCOUNT,
				subject: {
					case: "sharedBankAccount",
					value: { measureId: "m9", accountId: "901" },
				},
			},
			"/admin/measures/m9#linked-account-901",
		],
		[
			{
				kind: ReviewQueueItemKind.PAYMENT_ACCOUNT_PURGE_STUCK,
				subject: { case: "paymentAccount", value: { storeId: "57" } },
			},
			"/admin/merchants/57#payment-account",
		],
		[
			{
				kind: ReviewQueueItemKind.MODERATION_CASE,
				subject: { case: "moderationCaseId", value: "mc1" },
			},
			"/admin/moderation/cases/mc1",
		],
		[
			{
				kind: ReviewQueueItemKind.CONTENT_MATCH,
				subject: { case: "matchReviewId", value: "mr1" },
			},
			"/admin/match-reviews/mr1",
		],
		[
			{
				kind: ReviewQueueItemKind.PAYMENT_REFUND_NEEDS_ACTION,
				subject: {
					case: "paymentRefund",
					value: { refundId: "rf1", orderNo: "O 1" },
				},
			},
			"/admin/anomalies?tab=refunds&order_no=O%201",
		],
		[
			{
				kind: ReviewQueueItemKind.PAYMENT_REFUND_DUPLICATE,
				subject: {
					case: "paymentRefundDuplicate",
					value: { duplicateId: "d1", orderNo: "O-2" },
				},
			},
			"/admin/anomalies?tab=refunds&order_no=O-2&list=duplicates",
		],
		[
			{
				kind: ReviewQueueItemKind.PAYMENT_DISPUTE_NEEDS_ASSIGNMENT,
				subject: {
					case: "paymentDispute",
					value: { disputeId: "dp1", orderNo: "O-3" },
				},
			},
			"/admin/anomalies?tab=disputes&order_no=O-3&dispute_id=dp1",
		],
		[
			{
				kind: ReviewQueueItemKind.PAYMENT_DISPUTE_DEBIT_UNREADABLE,
				subject: {
					case: "paymentDispute",
					value: { disputeId: "dp2", orderNo: "O 4" },
				},
			},
			"/admin/anomalies?tab=disputes&order_no=O%204&dispute_id=dp2",
		],
		[
			{
				kind: ReviewQueueItemKind.PAYMENT_EARNINGS_MISMATCH,
				subject: {
					case: "paymentEarningsMismatch",
					value: { orderNo: "O 5" },
				},
			},
			"/admin/transactions/O%205",
		],
	];
	assert.equal(cases.length, ALL_KIND_VALUES.length, "每種都有一筆");
	for (const [patch, want] of cases) assert.equal(itemHref(item(patch)), want);
	assert.equal(
		itemHref(item({ subject: { case: undefined, value: undefined } })),
		undefined,
	);
});

test("種類標籤：涵蓋 enum 的每個非 UNSPECIFIED 值；UNSPECIFIED 不顯示", () => {
	for (const value of ALL_KIND_VALUES) {
		assert.ok(queueKindText(value), `${ReviewQueueItemKind[value]} 沒有文字`);
	}
	assert.equal(Object.keys(QUEUE_KIND_TEXT).length, ALL_KIND_VALUES.length);
	assert.equal(queueKindText(ReviewQueueItemKind.UNSPECIFIED), undefined);
	const expected: [ReviewQueueItemKind, string][] = [
		[ReviewQueueItemKind.CASE_INQUIRY_OVERDUE, "跟進逾期的詢問"],
		[ReviewQueueItemKind.AUTHORITY_ORDER, "處理主管機關來函"],
		[ReviewQueueItemKind.AUTHORITY_TARGET_NOTICE, "確認是否告知被指名者"],
		[ReviewQueueItemKind.MEASURE_APPEAL, "裁定申覆"],
		[ReviewQueueItemKind.MEASURE_LIFT_REQUEST, "裁定解除請求"],
		[ReviewQueueItemKind.MEASURE_REVIEW, "複審停權"],
		[ReviewQueueItemKind.KYC_APPLICATION, "審核商家認證"],
		[ReviewQueueItemKind.PAYMENT_ACCOUNT_CREATE_FAILED, "重試建立收款帳戶"],
		[ReviewQueueItemKind.SHARED_BANK_ACCOUNT, "共用銀行帳號"],
		[ReviewQueueItemKind.PAYMENT_ACCOUNT_PURGE_STUCK, "處理無法關閉的收款帳戶"],
		[ReviewQueueItemKind.MODERATION_CASE, "決定檢舉案件"],
		[ReviewQueueItemKind.CONTENT_MATCH, "審核疑似重刊內容"],
		[ReviewQueueItemKind.PAYMENT_REFUND_NEEDS_ACTION, "退款失敗，待處理"],
		[ReviewQueueItemKind.PAYMENT_REFUND_DUPLICATE, "重複退款"],
		[
			ReviewQueueItemKind.PAYMENT_DISPUTE_NEEDS_ASSIGNMENT,
			"指定銀行爭議由哪張訂單負擔",
		],
		[
			ReviewQueueItemKind.PAYMENT_DISPUTE_DEBIT_UNREADABLE,
			"核對銀行爭議的扣款金額",
		],
		[ReviewQueueItemKind.PAYMENT_EARNINGS_MISMATCH, "收入明細不一致"],
	];
	assert.equal(expected.length, ALL_KIND_VALUES.length);
	for (const [kind, text] of expected) {
		assert.equal(queueKindText(kind), text, ReviewQueueItemKind[kind]);
	}
});

test("店家欄（#113）：店名｜店家 {id}｜-｜帳號 {id}", () => {
	assert.equal(queueStoreText(item()), "阿里山農場");
	assert.equal(queueStoreText(item({ storeName: "" })), "店家 55");
	assert.equal(
		queueStoreText(
			item({
				storeId: "",
				storeName: "",
				kind: ReviewQueueItemKind.AUTHORITY_ORDER,
				subject: { case: "authorityOrderId", value: "o1" },
			}),
		),
		"-",
	);
	assert.equal(
		queueStoreText(
			item({
				storeId: "",
				storeName: "",
				kind: ReviewQueueItemKind.AUTHORITY_TARGET_NOTICE,
				subject: {
					case: "authorityTarget",
					value: { orderId: "o1", position: 0, accountId: "101" },
				},
			}),
		),
		"帳號 101",
	);
});

test("頁面：標題、說明、欄位、列內容、連結；期限未逾期無色階、逾期 danger；title 是絕對時間", async () => {
	await withNow(async () => {
		await open(
			transportWith(() => ({
				items: [
					item(),
					item({
						kind: ReviewQueueItemKind.MEASURE_REVIEW,
						subject: { case: "measureId", value: "m3" },
						storeName: "",
						deadline: overdue(),
					}),
				],
			})),
		);
		assert.equal(doc().querySelector("h1")?.textContent, "待辦");
		assert.match(
			bodyText(),
			/檢舉案件、主管機關來函、措施與商家認證中等待處理的事項，依期限由急到緩。每\s*30 秒自動更新。/u,
		);
		assert.deepEqual(
			[...doc().querySelectorAll("thead th")].map((th) => th.textContent),
			["種類", "店家", "開始時間", "期限"],
		);
		const rows = cells();
		assert.deepEqual(rows[0], [
			"決定檢舉案件",
			"阿里山農場",
			"2026/10/19 12:00",
			"剩 2 天",
		]);
		assert.deepEqual(rows[1], [
			"複審停權",
			"店家 55",
			"2026/10/15 12:00",
			"已逾期 3 小時",
		]);
		const slas = doc().querySelectorAll("tbody .adm-sla");
		assert.equal(slas[0].className.includes("adm-sla--"), false);
		assert.ok(slas[1].classList.contains("adm-sla--danger"));
		assert.equal(slas[1].getAttribute("title"), "2026/10/20 09:00");
		assert.ok(
			doc().querySelector('tbody a[href="/admin/moderation/cases/c-1"]'),
		);
		assert.ok(doc().querySelector('tbody a[href="/admin/measures/m3"]'));
	});
});

test("篩選：所有種類送空陣列、單選送一個；換篩選回第一頁（不帶舊 token）", async () => {
	const requests: Req[] = [];
	await open(
		transportWith((req) => {
			requests.push(req);
			return { items: [item()], nextPageToken: "t2" };
		}),
	);
	assert.deepEqual(requests[0].kinds, []);
	const select = doc().querySelector("select") as HTMLSelectElement;
	assert.deepEqual(
		[...select.options].map((o) => o.textContent),
		[
			"所有種類",
			...ALL_KIND_VALUES.map(
				(v) => QUEUE_KIND_TEXT[v as keyof typeof QUEUE_KIND_TEXT],
			),
		],
	);
	await click("下一頁 ");
	await until(() => requests.at(-1)?.pageToken === "t2", "第二頁");
	await until(() => /第 2 頁/u.test(bodyText()), "第 2 頁的頁碼");
	await React.act(async () => {
		setValue(select, String(ReviewQueueItemKind.KYC_APPLICATION));
	});
	await until(
		() =>
			requests.at(-1)?.kinds.length === 1 && requests.at(-1)?.pageToken === "",
		"換篩選",
	);
	assert.deepEqual(requests.at(-1)?.kinds, [
		ReviewQueueItemKind.KYC_APPLICATION,
	]);
	await until(() => /第 1 頁/u.test(bodyText()), "第 1 頁的頁碼");
	await React.act(async () => {
		setValue(select, "");
	});
	await until(() => requests.at(-1)?.kinds.length === 0, "回到所有種類");
});

test("空狀態：沒有篩選「目前沒有待辦」，有篩選「沒有這個種類的待辦」", async () => {
	await open(transportWith(() => ({ items: [] })));
	assert.match(bodyText(), /目前沒有待辦/u);
	const select = doc().querySelector("select") as HTMLSelectElement;
	await React.act(async () => {
		setValue(select, String(ReviewQueueItemKind.MEASURE_APPEAL));
	});
	await until(() => bodyText().includes("沒有這個種類的待辦"), "篩選後空狀態");
	assert.doesNotMatch(bodyText(), /目前沒有待辦/u);
});

test("讀取失敗：網路層「待辦讀取失敗」、Connect 錯誤照伺服器的句子；重試成功後列出", async () => {
	let calls = 0;
	await open(
		transportWith(() => {
			calls += 1;
			if (calls === 1) throw withMessage(Code.Internal, "伺服器說的句子");
			return { items: [item()] };
		}),
	);
	assert.match(bodyText(), /伺服器說的句子/u);
	await click("重試");
	await until(
		() => cells().length === 1 && cells()[0][0] === "決定檢舉案件",
		"重試後列出",
	);

	const inner = transportWith(() => ({ items: [] }));
	const down: Transport = {
		...inner,
		unary: (() =>
			Promise.reject(
				ConnectError.from(new TypeError("Failed to fetch")),
			)) as Transport["unary"],
		stream: inner.stream.bind(inner),
	};
	await open(down);
	assert.match(bodyText(), /待辦讀取失敗/u);
});

test("分頁：只有一頁且沒有下一頁時不顯示分頁列", async () => {
	await open(transportWith(() => ({ items: [item()] })));
	assert.doesNotMatch(bodyText(), /第 \d+ 頁/u);
});

test("30 秒更新：頁面以 LIST_REFRESH_MS 輪詢，常數是 30 秒", async () => {
	const { LIST_REFRESH_MS } = requireFromTest("../src/lib/use-now") as {
		LIST_REFRESH_MS: number;
	};
	assert.equal(LIST_REFRESH_MS, 30_000);
	const source = await readFile("src/app/admin/queue/page.tsx", "utf8");
	assert.match(source, /refetchInterval: LIST_REFRESH_MS/u);
	assert.match(source, /useNow\(LIST_REFRESH_MS\)/u);
});

test("側欄：「待辦」是「賣家 / 商品」的第一項（錨點在 scroll-to-hash.test.ts 掛載真實頁面驗證）", async () => {
	const sidebar = await readFile("src/components/Layout/Sidebar.tsx", "utf8");
	const section = sidebar.indexOf('section: "賣家 / 商品"');
	const queue = sidebar.indexOf('href: "/admin/queue"');
	assert.ok(queue > section);
	assert.ok(queue < sidebar.indexOf('href: "/admin/merchants"'), "最上面");
	assert.match(sidebar, /label: "待辦"/u);
});

test("收入明細不一致：說明帶已記與應得金額；沒有金額時不顯示", () => {
	const mismatch = (value: Record<string, unknown>) =>
		item({
			kind: ReviewQueueItemKind.PAYMENT_EARNINGS_MISMATCH,
			subject: { case: "paymentEarningsMismatch", value },
		});
	const text = queueItemDescription(
		mismatch({
			orderNo: "O-5",
			recordedAmount: { currencyCode: "TWD", units: BigInt(101) },
			expectedAmount: { currencyCode: "TWD", units: BigInt(100) },
		}),
	);
	assert.match(
		text ?? "",
		/^這張訂單的收入明細合計是 .*101.*，應得金額是 .*100.*。款項轉帳不受影響，請工程人員查明原因。$/,
	);
	assert.equal(queueItemDescription(mismatch({ orderNo: "O-5" })), undefined);
	assert.equal(queueItemDescription(item()), undefined);
});

test("判錯比例：顯示分子分母，分母為零時不顯示成 0%", async () => {
	await open(
		transportWith(() => ({ items: [] }), {
			wrongSampleCount: 1,
			liftedContentMatchCount: 4,
		}),
	);
	await until(() => bodyText().includes("樣本錯了 1 / 4"), "比例");
	assert.match(bodyText(), /沒有違規圖片 -/u);
	assert.doesNotMatch(bodyText(), /0%/u);
});
