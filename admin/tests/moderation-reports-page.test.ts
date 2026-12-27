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
	ReportMark,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { ReportTargetKind } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { ViolationSeverity } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import {
	bodyText,
	byId,
	clickElement,
	dom,
	mount,
	navigation,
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
		targetSummary: `摘要-${id}`,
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
	navigation.search = "";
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

test("一個案件一列：對象、類別、嚴重度、檢舉數、期限、狀態；預設進行中、依期限、第一頁 token 為空", async () => {
	const { requests, transport } = setup(PAGES);
	await open(transport);
	const first = requests[0];
	assert.equal(first?.state, CaseState.OPEN);
	assert.deepEqual(first?.targetKinds, []);
	assert.deepEqual(first?.categories, []);
	assert.deepEqual(first?.severities, []);
	assert.equal(first?.awaitingSeller, false);
	assert.equal(first?.order, CaseOrder.DUE_TIME);
	assert.equal(first?.pageToken, "");
	const rows = rowTexts();
	assert.equal(rows.length, 2);
	assert.deepEqual(rows[0]?.slice(0, 4), ["留言・摘要-c1", "-", "低", "4"]);
	assert.equal(rows[0]?.[5], "進行中");
	assert.equal(rows[1]?.[3], "5");
	assert.deepEqual(
		[...dom.window.document.querySelectorAll("thead th")].map(
			(th) => th.textContent,
		),
		["對象", "類別", "嚴重度", "檢舉數", "期限", "狀態"],
	);
	const link = dom.window.document.querySelector("tbody a");
	assert.equal(link?.getAttribute("href"), "/admin/moderation/cases/c1");
	assert.ok(!bodyText().includes("第 2 頁"));
});

test("下一頁帶回傳的 token，上一頁退回前一個 token", async () => {
	const { requests, transport } = setup(PAGES);
	await open(transport);
	await click("下一頁");
	await until(() => bodyText().includes("摘要-c3"), "第二頁的列");
	await click("下一頁");
	await until(() => requests.at(-1)?.pageToken === "t3", "第三頁的請求");
	await until(() => bodyText().includes("摘要-c4"), "第三頁的列");
	assert.equal(pager("下一頁").disabled, true);
	await click("上一頁");
	await until(() => bodyText().includes("摘要-c3"), "回到第二頁的列");
	assert.equal(requests.at(-1)?.pageToken, "t2");
	assert.ok(bodyText().includes("第 2 頁"));
	await click("上一頁");
	await until(() => bodyText().includes("摘要-c1"), "回到第一頁的列");
	assert.equal(requests.at(-1)?.pageToken, "");
});

const select = async (label: string, value: number | string) => {
	const node = dom.window.document.querySelector(
		`select[aria-label="${label}"]`,
	);
	assert.ok(node, label);
	await React.act(async () => {
		setValue(node, String(value));
	});
};

test("換篩選回第一頁，篩選帶進請求也寫進網址", async () => {
	const { requests, transport } = setup(PAGES);
	await open(transport);
	await click("下一頁");
	await until(() => requests.at(-1)?.pageToken === "t2", "第二頁的請求");
	assert.equal(navigation.search, "p=t2");

	await select("對象種類", ReportTargetKind.POST);
	await select("類別", PolicyCategory.FRAUD);
	await select("嚴重度", ViolationSeverity.CRITICAL);
	await clickElement(
		dom.window.document.querySelector(
			'input[type="checkbox"]',
		) as HTMLInputElement,
	);
	await until(() => requests.at(-1)?.awaitingSeller === true, "等賣家的請求");
	const last = requests.at(-1);
	assert.deepEqual(last?.targetKinds, [ReportTargetKind.POST]);
	assert.deepEqual(last?.categories, [PolicyCategory.FRAUD]);
	assert.deepEqual(last?.severities, [ViolationSeverity.CRITICAL]);
	assert.equal(last?.pageToken, "");
	assert.equal(
		navigation.search,
		"target=POST&category=FRAUD&severity=CRITICAL&awaiting=1",
	);

	await click("已結案");
	await until(
		() => requests.at(-1)?.state === CaseState.CLOSED,
		"已結案的請求",
	);
	assert.equal(requests.at(-1)?.awaitingSeller, false);
	assert.equal(requests.at(-1)?.order, CaseOrder.CREATE_TIME);
	assert.ok(!bodyText().includes("等賣家回覆"));
});

test("從網址還原分頁籤、篩選與頁碼；案件連結帶回列表的查詢", async () => {
	const { requests, transport } = setup(PAGES);
	navigation.search = "tab=closed&severity=HIGH&p=t2";
	const m = mount(h(Page), transport);
	await m.render();
	await until(() => bodyText().includes("摘要-c3"), "第二頁的列");
	assert.equal(requests[0]?.state, CaseState.CLOSED);
	assert.deepEqual(requests[0]?.severities, [ViolationSeverity.HIGH]);
	assert.equal(requests[0]?.pageToken, "t2");
	assert.ok(bodyText().includes("第 2 頁"));
	assert.equal(
		dom.window.document.querySelector("tbody a")?.getAttribute("href"),
		"/admin/moderation/cases/c3?list=tab%3Dclosed%26severity%3DHIGH%26p%3Dt2",
	);
});

test("全部檢舉：列出單筆檢舉並點進所屬案件的那一筆；清除的摘要顯示內容已清除", async () => {
	const requests: unknown[] = [];
	const transport = createRouterTransport(({ service }) => {
		service(ModerationAdminService, {
			listCases: () => ({ cases: [] }),
			listReports: (req: unknown) => {
				requests.push(req);
				return {
					reports: [
						{
							id: "r-1",
							caseId: "c9",
							target: { kind: ReportTargetKind.PRODUCT, id: "p-1" },
							targetSnapshotCleared: true,
							categories: [PolicyCategory.FOOD_SAFETY],
							mark: ReportMark.DUPLICATE,
							createTime: timestampFromMs(T0),
						},
					],
				};
			},
		} as never);
	});
	await open(transport);
	await click("全部檢舉");
	await until(() => bodyText().includes("商品・內容已清除"), "單筆檢舉");
	assert.equal(
		dom.window.document.querySelector("tbody a")?.getAttribute("href"),
		"/admin/moderation/cases/c9?list=tab%3Dreports#report-r-1",
	);
	assert.ok(bodyText().includes("重複檢舉"));
	assert.equal(requests.length, 1);
	assert.equal(
		dom.window.document.querySelector('select[aria-label="嚴重度"]'),
		null,
	);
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

test("列上顯示嚴重度、處理期限、暫停與等賣家", async () => {
	const transport = createRouterTransport(({ service }) => {
		service(ModerationAdminService, {
			listCases: () => ({
				cases: [
					kase("late", {
						severity: ViolationSeverity.CRITICAL,
						reportCount: BigInt(3),
						supplementCount: BigInt(1),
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
	assert.equal(rows[0]?.[2], "嚴重");
	assert.equal(rows[0]?.[3], "3 有補充");
	assert.match(rows[0]?.[4] ?? "", /^已逾期 /u);
	assert.equal(rows[1]?.[5], "進行中等賣家");
	assert.equal(rows[1]?.[4], "暫停中（等賣家）");
});
