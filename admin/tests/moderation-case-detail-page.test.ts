import assert from "node:assert/strict";
import test from "node:test";
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { createRouterTransport, type Transport } from "@connectrpc/connect";
import {
	MeasureKind,
	ViolationStatus,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import {
	CaseDecision,
	type CaseFindingSchema,
	CaseMeasureRelation,
	type CaseMeasureSchema,
	CaseReportSchema,
	CaseSchema,
	CaseState,
	type DecideCaseRequest,
	ModerationAdminService,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import {
	MeasureState,
	ViolationSeverity,
} from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import {
	bodyText,
	buttonByText,
	byId,
	click,
	dom,
	maybeById,
	mount,
	navigation,
	React,
	requireFromTest,
	setValue,
	until,
} from "./fixtures/dom-harness";
import { versionConflict } from "./fixtures/report-fixtures";

const { ToastProvider } = requireFromTest("../src/components/UI/Toast") as {
	ToastProvider: unknown;
};
const Page = requireFromTest("../src/app/admin/moderation/cases/[id]/page")
	.default as unknown;
const h = React.createElement;
const T0 = Date.UTC(2026, 10, 1);

function kase(patch: MessageInitShape<typeof CaseSchema> = {}) {
	const init = {
		id: "case-1",
		target: { kind: SubjectKind.COMMENT, id: "comment-1" },
		state: CaseState.OPEN,
		createTime: timestampFromMs(T0),
		etag: "etag-7",
		canDecide: patch.state !== CaseState.CLOSED,
		...patch,
	};
	return create(CaseSchema, init as MessageInitShape<typeof CaseSchema>);
}

const reports = [
	create(CaseReportSchema, {
		id: "r-new",
		reporter: { case: "reporterBuyerId", value: "b-2" },
		createTime: timestampFromMs(T0 + 2000),
		submissions: [
			{
				seq: 0,
				category: PolicyCategory.SPAM,
				description: "新的檢舉",
				createTime: timestampFromMs(T0 + 2000),
			},
		],
	}),
	create(CaseReportSchema, {
		id: "r-old",
		reporter: { case: "reporterStoreId", value: "7" },
		createTime: timestampFromMs(T0 + 1000),
		submissions: [
			{
				seq: 0,
				category: PolicyCategory.HATE,
				description: "舊的檢舉",
				createTime: timestampFromMs(T0 + 1000),
			},
			{
				seq: 1,
				category: PolicyCategory.HARASSMENT,
				description: "後來補的說明",
				createTime: timestampFromMs(T0 + 1500),
			},
		],
	}),
];

function setup(
	current: () => ReturnType<typeof kase>,
	onDecide: (req: DecideCaseRequest) => unknown = () => ({}),
	records: () => {
		findings?: MessageInitShape<typeof CaseFindingSchema>[];
		measures?: MessageInitShape<typeof CaseMeasureSchema>[];
	} = () => ({}),
) {
	const decides: DecideCaseRequest[] = [];
	let reads = 0;
	const transport: Transport = createRouterTransport(({ service }) => {
		service(ModerationAdminService, {
			listCaseNotes: () => ({ notes: [] }),
			listCaseInquiries: () => ({ inquiries: [] }),
			listCaseReports: () => ({ reports: [...reports].reverse() }),
			getCase: () => {
				reads++;
				return {
					case: current(),
					canCreateMeasure: true,
					creatableMeasureKinds: [
						MeasureKind.WARNING,
						MeasureKind.BUYER_RESTRICTION,
						MeasureKind.ACCOUNT_SUSPENSION,
					],
					...records(),
				};
			},
			decideCase: (req: DecideCaseRequest) => {
				decides.push(req);
				return onDecide(req);
			},
		} as never);
	});
	return { decides, transport, reads: () => reads };
}

async function open(transport: Transport) {
	navigation.params = { id: "case-1" };
	const m = mount(h(ToastProvider, null, h(Page)), transport);
	await m.render();
	return m;
}

const pick = (id: string, value: number | string) =>
	React.act(async () => {
		setValue(byId(id), String(value));
	});

test("案件與全部檢舉，舊到新", async () => {
	const { transport } = setup(() => kase());
	await open(transport);
	const text = bodyText();
	assert.ok(text.includes("留言") && text.includes("comment-1"));
	assert.ok(text.indexOf("舊的檢舉") < text.indexOf("新的檢舉"));
	assert.ok(
		text.includes("補充 1・") &&
			text.indexOf("舊的檢舉") < text.indexOf("後來補的說明") &&
			text.indexOf("後來補的說明") < text.indexOf("新的檢舉"),
	);
	assert.equal(text.split("處理中").length - 1, 2);
	assert.ok(
		text.includes("檢舉人（買家）b-2") && text.includes("檢舉人（店家）7"),
	);
});

test("進行中的案件：決定不違規帶讀到的 etag，不帶處置欄位", async () => {
	const { transport, decides } = setup(() => kase());
	await open(transport);
	await click("決定");
	await pick("moderation-decision", CaseDecision.NO_VIOLATION);
	await click("確認決定");
	await until(() => decides.length === 1, "DecideCase 的請求");
	const req = decides[0];
	assert.equal(req?.id, "case-1");
	assert.equal(req?.etag, "etag-7");
	assert.equal(req?.decision, CaseDecision.NO_VIOLATION);
	assert.equal(req?.action.case, undefined);
});

test("違規：留言可選處置，隱藏帶類別、嚴重度與理由；沒填理由不送出", async () => {
	const { transport, decides } = setup(() => kase());
	await open(transport);
	await click("決定");
	await pick("moderation-decision", CaseDecision.VIOLATION);
	await pick("moderation-action", "hide");
	await pick("moderation-category", PolicyCategory.SPAM);
	await click("確認決定");
	assert.equal(decides.length, 0);
	assert.ok(bodyText().includes("請填寫給作者的理由"));
	await pick("moderation-reason", "  廣告洗版  ");
	await click("確認決定");
	assert.equal(decides.length, 0);
	assert.ok(bodyText().includes("請選擇嚴重度"));
	await pick("moderation-severity", ViolationSeverity.LOW);
	await click("確認決定");
	await until(() => decides.length === 1, "DecideCase 的請求");
	const req = decides[0];
	assert.equal(req?.etag, "etag-7");
	assert.equal(req?.action.case, "hide");
	if (req?.action.case !== "hide") return;
	assert.equal(req.action.value.category, PolicyCategory.SPAM);
	assert.equal(req.action.value.severity, ViolationSeverity.LOW);
	assert.equal(req.action.value.reason, "廣告洗版");
});

function buyerKind(req: DecideCaseRequest | undefined) {
	assert.equal(req?.action.case, "measure");
	if (req?.action.case !== "measure") return undefined;
	const target = req.action.value.target;
	assert.equal(target.case, "buyer");
	return target.case === "buyer" ? target.value.kind : undefined;
}

test("警告：要選嚴重度才送出，沒有期限欄位", async () => {
	const { transport, decides } = setup(() => kase());
	await open(transport);
	await click("決定");
	await pick("moderation-decision", CaseDecision.VIOLATION);
	await pick("moderation-action", "warn");
	await pick("moderation-category", PolicyCategory.SPAM);
	await pick("moderation-reason", "廣告洗版");
	await click("確認決定");
	assert.equal(decides.length, 0);
	assert.ok(bodyText().includes("請選擇嚴重度"));
	assert.equal(maybeById("moderation-period"), null);
	await pick("moderation-severity", ViolationSeverity.LOW);
	await click("確認決定");
	await until(() => decides.length === 1, "DecideCase 的請求");
	assert.equal(buyerKind(decides[0])?.case, "warning");
});

for (const [name, action, kind] of [
	["限制買家功能", "restrict", "restriction"],
	["停權", "ban", "suspension"],
] as const) {
	test(`${name}：要選期限；直到解除與指定到期時間`, async () => {
		const { transport, decides } = setup(() => kase());
		await open(transport);
		await click("決定");
		await pick("moderation-decision", CaseDecision.VIOLATION);
		await pick("moderation-action", action);
		await pick("moderation-category", PolicyCategory.SPAM);
		await pick("moderation-reason", "廣告洗版");
		await pick("moderation-severity", ViolationSeverity.LOW);
		await click("確認決定");
		assert.equal(decides.length, 0);
		assert.ok(bodyText().includes("請選擇期限"));
		await pick("moderation-period", "until");
		await click("確認決定");
		assert.ok(bodyText().includes("請填寫到期時間"));
		await pick("moderation-end-time", "2020-01-01T00:00");
		await click("確認決定");
		assert.ok(bodyText().includes("到期時間必須晚於現在"));
		assert.equal(decides.length, 0);
		await pick("moderation-end-time", "2099-01-02T03:04");
		await click("確認決定");
		await until(() => decides.length === 1, "DecideCase 的請求");
		const sent = buyerKind(decides[0]);
		assert.equal(sent?.case, kind);
		if (sent?.case === "restriction" || sent?.case === "suspension") {
			assert.equal(sent.value.period.case, "endTime");
		}
	});

	test(`${name}：直到解除`, async () => {
		const { transport, decides } = setup(() => kase());
		await open(transport);
		await click("決定");
		await pick("moderation-decision", CaseDecision.VIOLATION);
		await pick("moderation-action", action);
		await pick("moderation-category", PolicyCategory.SPAM);
		await pick("moderation-reason", "廣告洗版");
		await pick("moderation-severity", ViolationSeverity.LOW);
		await pick("moderation-period", "lifted");
		await click("確認決定");
		await until(() => decides.length === 1, "DecideCase 的請求");
		const sent = buyerKind(decides[0]);
		if (sent?.case === "restriction" || sent?.case === "suspension") {
			assert.deepEqual(sent.value.period, {
				case: "untilLifted",
				value: true,
			});
		} else {
			assert.fail(`kind = ${sent?.case}`);
		}
	});
}

test("案件已有生效的認定：可選不新增處分，請求不帶處置；沒有認定時沒有這個選項", async () => {
	const none = setup(() => kase());
	await open(none.transport);
	await click("決定");
	await pick("moderation-decision", CaseDecision.VIOLATION);
	assert.ok(!byId("moderation-action").textContent?.includes("不新增處分"));
});

test("案件已有生效的認定：選不新增處分就直接送出", async () => {
	const { transport, decides } = setup(
		() => kase(),
		undefined,
		() => ({
			findings: [
				{
					id: "f-1",
					category: PolicyCategory.SPAM,
					severity: ViolationSeverity.LOW,
					status: ViolationStatus.ENFORCED,
				},
			],
		}),
	);
	await open(transport);
	await click("決定");
	await pick("moderation-decision", CaseDecision.VIOLATION);
	await pick("moderation-action", "record");
	assert.equal(maybeById("moderation-category"), null);
	assert.equal(maybeById("moderation-severity"), null);
	await click("確認決定");
	await until(() => decides.length === 1, "DecideCase 的請求");
	assert.equal(decides[0]?.action.case, undefined);
	assert.equal(decides[0]?.decision, CaseDecision.VIOLATION);
});

test("下架：店家唯讀取自快照，只填嚴重度，請求不帶店家", async () => {
	const { transport, decides } = setup(() => kase({ storeId: "store-9" }));
	await open(transport);
	await click("決定");
	await pick("moderation-decision", CaseDecision.VIOLATION);
	await pick("moderation-action", "takedown");
	await pick("moderation-category", PolicyCategory.HARASSMENT);
	await pick("moderation-reason", "騷擾");
	assert.equal(byId("moderation-store-id").textContent, "store-9");
	assert.equal(byId("moderation-store-id").tagName, "DIV");
	await click("確認決定");
	assert.equal(decides.length, 0);
	assert.ok(bodyText().includes("請選擇嚴重度"));
	await pick("moderation-severity", ViolationSeverity.MEDIUM);
	await click("確認決定");
	await until(() => decides.length === 1, "DecideCase 的請求");
	const action = decides[0]?.action;
	assert.ok(
		action?.case === "measure" &&
			action.value.target.case === "contentTakedown" &&
			action.value.target.value.severity === ViolationSeverity.MEDIUM,
	);
	assert.ok(!("storeId" in (decides[0] ?? {})));
});

test("下架：案件沒有快照店家時不送出", async () => {
	const { transport, decides } = setup(() => kase());
	await open(transport);
	await click("決定");
	await pick("moderation-decision", CaseDecision.VIOLATION);
	await pick("moderation-action", "takedown");
	await pick("moderation-category", PolicyCategory.HARASSMENT);
	await pick("moderation-reason", "騷擾");
	await pick("moderation-severity", ViolationSeverity.MEDIUM);
	await click("確認決定");
	assert.equal(decides.length, 0);
	assert.ok(bodyText().includes("沒有內容快照的店家"));
});

test("案件頁列出認定與處分：建立、沿用、連上；處分都連到措施頁", async () => {
	const { transport } = setup(
		() => kase({ state: CaseState.CLOSED, decision: CaseDecision.VIOLATION }),
		undefined,
		() => ({
			findings: [
				{
					id: "f-1",
					category: PolicyCategory.SPAM,
					severity: ViolationSeverity.LOW,
					status: ViolationStatus.ENFORCED,
				},
				{
					id: "f-2",
					category: PolicyCategory.HATE,
					severity: ViolationSeverity.HIGH,
					status: ViolationStatus.REVOKED,
				},
			],
			measures: [
				{
					measureId: "m-created",
					relation: CaseMeasureRelation.CREATED,
					kind: MeasureKind.BUYER_RESTRICTION,
					state: MeasureState.ACTIVE,
					subject: { case: "buyerId", value: "5" },
				},
				{
					measureId: "m-reused",
					relation: CaseMeasureRelation.REUSED,
					kind: MeasureKind.CONTENT_TAKEDOWN,
					state: MeasureState.ISSUED,
					subject: { case: "storeId", value: "9" },
				},
				{
					measureId: "m-linked",
					relation: CaseMeasureRelation.LINKED,
					kind: MeasureKind.WARNING,
					state: MeasureState.ISSUED,
					subject: { case: "buyerId", value: "5" },
				},
			],
		}),
	);
	await open(transport);
	const text = bodyText();
	for (const part of [
		"認定（2）",
		"處分（3）",
		"成立",
		"已撤銷",
		"本案建立",
		"沿用既有處分",
		"直接處分連上",
		"限制買家功能",
	]) {
		assert.ok(text.includes(part), part);
	}
	const links = [...dom.window.document.querySelectorAll("a")].map((a) =>
		a.getAttribute("href"),
	);
	assert.ok(links.includes("/admin/measures/m-reused"));
	assert.ok(links.includes("/admin/measures/m-created"));
});

test("已結案是終態：沒有決定的操作，顯示決定結果", async () => {
	const { transport } = setup(() =>
		kase({
			state: CaseState.CLOSED,
			decision: CaseDecision.VIOLATION,
			decisionNote: "已依社群規範處理",
			decidedBy: "admin-1",
			resolveTime: timestampFromMs(T0 + 5000),
		}),
	);
	await open(transport);
	assert.ok(buttonByText("決定") === undefined);
	assert.equal(maybeById("moderation-decision"), null);
	assert.ok(bodyText().includes("已依社群規範處理"));
});

test("版本衝突：重讀案件，對話框留著並說明", async () => {
	let version = "etag-7";
	const { transport, decides, reads } = setup(
		() => kase({ etag: version }),
		() => {
			version = "etag-8";
			throw versionConflict();
		},
	);
	await open(transport);
	await click("決定");
	await pick("moderation-decision", CaseDecision.NO_VIOLATION);
	await click("確認決定");
	await until(() => decides.length === 1 && reads() >= 2, "衝突後重讀");
	await until(() => bodyText().includes("頁面已重新載入"), "衝突說明");
	await click("確認決定");
	await until(() => decides.length === 2, "用新版本重送");
	assert.equal(decides[1]?.etag, "etag-8");
});

test("版本衝突後重讀發現案件已結案：對話框消失，衝突說明改用 toast", async () => {
	let closed = false;
	const { transport, decides } = setup(
		() =>
			closed
				? kase({ state: CaseState.CLOSED, decision: CaseDecision.NO_VIOLATION })
				: kase(),
		() => {
			closed = true;
			throw versionConflict();
		},
	);
	await open(transport);
	await click("決定");
	await pick("moderation-decision", CaseDecision.NO_VIOLATION);
	await click("確認決定");
	await until(() => decides.length === 1, "DecideCase 的請求");
	await until(() => maybeById("moderation-decision") === null, "對話框關閉");
	await until(
		() => bodyText().includes("頁面已重新載入"),
		"衝突說明留在頁面上",
	);
	assert.ok(buttonByText("決定") === undefined);
});
