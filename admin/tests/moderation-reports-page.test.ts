import assert from "node:assert/strict";
import test from "node:test";
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { createRouterTransport, type Transport } from "@connectrpc/connect";
import {
	CaseOrder,
	CaseSchema,
	CaseState,
	type ListCasesRequestSchema,
	ModerationAdminService,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { ReportTargetKind } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { ViolationSeverity } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	bodyText,
	byId,
	clickElement,
	dom,
	mount,
	React,
	requireFromTest,
	setValue,
	until,
} from "./fixtures/dom-harness";

const Page = requireFromTest("../src/app/admin/reports/page")
	.default as unknown;
const h = React.createElement;

const T0 = Date.UTC(2026, 10, 1, 0, 0, 0);

function kase(id: string, patch: MessageInitShape<typeof CaseSchema> = {}) {
	const init = {
		id,
		target: { kind: ReportTargetKind.COMMENT, id: `content-${id}` },
		state: CaseState.OPEN,
		createTime: timestampFromMs(T0),
		etag: "e1",
		reportCount: BigInt(1),
		severity: ViolationSeverity.LOW,
		...patch,
	};
	return create(CaseSchema, init as MessageInitShape<typeof CaseSchema>);
}

type Req = ReturnType<typeof create<typeof ListCasesRequestSchema>>;

function setup(pages: Record<string, { ids: string[]; next: string }>) {
	const requests: Req[] = [];
	const transport: Transport = createRouterTransport(({ service }) => {
		service(ModerationAdminService, {
			listCases: (req: Req) => {
				requests.push(req);
				const page = pages[req.pageToken] ?? { ids: [], next: "" };
				return {
					cases: page.ids.map((id, i) =>
						kase(id, { reportCount: BigInt(i + 4) }),
					),
					nextPageToken: page.next,
				};
			},
		} as never);
	});
	return { requests, transport };
}

async function open(transport: Transport) {
	const m = mount(h(Page), transport);
	await m.render();
	return m;
}

const pager = (label: string) =>
	[...dom.window.document.querySelectorAll("button")].find((b) =>
		b.textContent?.includes(label),
	) as HTMLButtonElement;
const click = (label: string) => clickElement(pager(label));

const rowTexts = () =>
	[...dom.window.document.querySelectorAll("tbody tr")].map((tr) =>
		[...tr.querySelectorAll("td")].map((td) => td.textContent),
	);

const PAGES = {
	"": { ids: ["c1", "c2"], next: "t2" },
	t2: { ids: ["c3"], next: "t3" },
	t3: { ids: ["c4"], next: "" },
};

test("一個案件一列：對象種類、對象、狀態；預設只看進行中、第一頁 token 為空", async () => {
	const { requests, transport } = setup(PAGES);
	await open(transport);
	const first = requests[0];
	assert.equal(first?.state, CaseState.OPEN);
	assert.deepEqual(first?.targetKinds, []);
	assert.equal(first?.awaitingSeller, false);
	assert.equal(first?.order, CaseOrder.CREATE_TIME);
	assert.equal(first?.pageToken, "");
	const rows = rowTexts();
	assert.equal(rows.length, 2);
	assert.deepEqual(rows[0]?.slice(0, 3), ["留言", "content-c1", "4"]);
	assert.equal(rows[0]?.[4], "進行中");
	assert.equal(rows[1]?.[2], "5");
	assert.ok(
		[...dom.window.document.querySelectorAll("thead th")].some(
			(th) => th.textContent === "檢舉數",
		),
	);
	const link = dom.window.document.querySelector("tbody a");
	assert.equal(link?.getAttribute("href"), "/admin/moderation/cases/c1");
	assert.ok(!bodyText().includes("第 2 頁"));
});

test("下一頁帶回傳的 token，上一頁退回前一個 token", async () => {
	const { requests, transport } = setup(PAGES);
	await open(transport);
	await click("下一頁");
	await until(() => bodyText().includes("content-c3"), "第二頁的列");
	await click("下一頁");
	await until(() => requests.at(-1)?.pageToken === "t3", "第三頁的請求");
	await until(() => bodyText().includes("content-c4"), "第三頁的列");
	assert.equal(pager("下一頁").disabled, true);
	await click("上一頁");
	await until(() => bodyText().includes("content-c3"), "回到第二頁的列");
	assert.equal(requests.at(-1)?.pageToken, "t2");
	assert.ok(bodyText().includes("第 2 頁"));
	await click("上一頁");
	await until(() => bodyText().includes("content-c1"), "回到第一頁的列");
	assert.equal(requests.at(-1)?.pageToken, "");
});

test("換篩選回第一頁，並帶新的狀態與對象種類", async () => {
	const { requests, transport } = setup(PAGES);
	await open(transport);
	await click("下一頁");
	await until(() => requests.at(-1)?.pageToken === "t2", "第二頁的請求");
	const select = dom.window.document.querySelector(
		'select[aria-label="對象種類"]',
	);
	assert.ok(select);
	await React.act(async () => {
		setValue(select, String(ReportTargetKind.POST));
	});
	await until(
		() => requests.at(-1)?.targetKinds[0] === ReportTargetKind.POST,
		"換對象種類的請求",
	);
	assert.equal(requests.at(-1)?.pageToken, "");
	assert.equal(requests.at(-1)?.state, CaseState.OPEN);
	const state = dom.window.document.querySelector(
		'select[aria-label="案件狀態"]',
	);
	assert.ok(state);
	await React.act(async () => {
		setValue(state, "closed");
	});
	await until(
		() => requests.at(-1)?.state === CaseState.CLOSED,
		"換狀態的請求",
	);
	assert.equal(requests.at(-1)?.pageToken, "");
});

test("沒有符合的案件顯示空狀態", async () => {
	const { transport } = setup({ "": { ids: [], next: "" } });
	await open(transport);
	assert.ok(bodyText().includes("沒有符合條件的案件"));
	assert.ok(byId);
});

test("四種來源的對象都能列出與篩選，含商品與店家", async () => {
	const { requests, transport } = setup(PAGES);
	await open(transport);
	const select = dom.window.document.querySelector(
		'select[aria-label="對象種類"]',
	);
	assert.ok(select);
	for (const kind of [ReportTargetKind.PRODUCT, ReportTargetKind.STORE]) {
		await React.act(async () => {
			setValue(select, String(kind));
		});
		await until(
			() => requests.at(-1)?.targetKinds[0] === kind,
			"商品與店家的篩選",
		);
	}
});

test("依期限排序與等賣家：換排序回第一頁並帶 order；等賣家帶進行中與 awaiting_seller", async () => {
	const { requests, transport } = setup(PAGES);
	await open(transport);
	await click("下一頁");
	await until(() => requests.at(-1)?.pageToken === "t2", "第二頁的請求");
	const order = dom.window.document.querySelector('select[aria-label="排序"]');
	assert.ok(order);
	await React.act(async () => {
		setValue(order, String(CaseOrder.DUE_TIME));
	});
	await until(
		() => requests.at(-1)?.order === CaseOrder.DUE_TIME,
		"期限排序的請求",
	);
	assert.equal(requests.at(-1)?.pageToken, "");
	const state = dom.window.document.querySelector(
		'select[aria-label="案件狀態"]',
	);
	assert.ok(state);
	await React.act(async () => {
		setValue(state, "awaiting-seller");
	});
	await until(() => requests.at(-1)?.awaitingSeller === true, "等賣家的請求");
	assert.equal(requests.at(-1)?.state, CaseState.OPEN);
});

test("列上顯示嚴重度、處理期限、暫停與等賣家", async () => {
	const transport = createRouterTransport(({ service }) => {
		service(ModerationAdminService, {
			listCases: () => ({
				cases: [
					kase("late", {
						severity: ViolationSeverity.CRITICAL,
						dueTime: timestampFromMs(Date.now() - 3600000),
					}),
					kase("paused", {
						dueTime: timestampFromMs(T0),
						pausedTime: timestampFromMs(T0),
						awaitingSeller: true,
					}),
				],
			}),
		} as never);
	});
	await open(transport);
	const rows = rowTexts();
	assert.equal(rows[0]?.[3], "嚴重");
	assert.match(rows[0]?.[5] ?? "", /^已逾期 /u);
	assert.equal(rows[1]?.[4], "進行中等賣家");
	assert.equal(rows[1]?.[5], "暫停中（等賣家）");
});
