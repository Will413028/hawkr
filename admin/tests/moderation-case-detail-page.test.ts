import assert from "node:assert/strict";
import test from "node:test";
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import {
	Code,
	ConnectError,
	createRouterTransport,
	type Transport,
} from "@connectrpc/connect";
import { BadRequestSchema } from "@hawkr/api/gen/google/rpc/error_details_pb";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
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
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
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
	clickElement,
	dom,
	maybeById,
	mount,
	navigation,
	React,
	requireFromTest,
	setValue,
	until,
} from "./fixtures/dom-harness";
import {
	accountReferencesById,
	adminsById,
	storesById,
} from "./fixtures/reference-handlers";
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
		...(patch.storeId ? {} : { buyerId: "b-1" }),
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
		snapshots?: unknown[];
		contentTakedownActive?: boolean;
		measures?: MessageInitShape<typeof CaseMeasureSchema>[];
	} = () => ({}),
) {
	const decides: DecideCaseRequest[] = [];
	let reads = 0;
	const transport: Transport = createRouterTransport(({ service }) => {
		service(IdentityAdminService, {
			batchGetAccountReferences: accountReferencesById,
			batchGetAdmins: adminsById,
		} as never);
		service(SellerAdminService, { batchGetStores: storesById } as never);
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
	await until(() => !bodyText().includes("名稱載入中"), "檢舉人名稱");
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
		text.includes("檢舉人（買家）名稱b-2") &&
			text.includes("檢舉人（店家）名稱7"),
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
	assert.equal(req?.measure, undefined);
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
	const target = req?.measure?.target;
	assert.equal(req?.measure?.reason, "廣告洗版");
	assert.equal(target?.case, "buyerContentTakedown");
	if (target?.case !== "buyerContentTakedown") return;
	assert.equal(target.value.category, PolicyCategory.SPAM);
	assert.equal(target.value.severity, ViolationSeverity.LOW);
});

test("違規：給作者的理由 2000 字可送出，2001 字擋下", async () => {
	const { transport, decides } = setup(() => kase());
	await open(transport);
	await click("決定");
	await pick("moderation-decision", CaseDecision.VIOLATION);
	await pick("moderation-action", "hide");
	await pick("moderation-category", PolicyCategory.SPAM);
	await pick("moderation-severity", ViolationSeverity.LOW);
	await pick("moderation-reason", "字".repeat(2001));
	await click("確認決定");
	assert.equal(decides.length, 0);
	assert.ok(bodyText().includes("給作者的理由最多 2000 字"));
	await pick("moderation-reason", "字".repeat(2000));
	await click("確認決定");
	await until(() => decides.length === 1, "DecideCase 的請求");
});

function buyerKind(req: DecideCaseRequest | undefined) {
	const target = req?.measure?.target;
	assert.equal(target?.case, "buyer");
	return target?.case === "buyer" ? target.value.kind : undefined;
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
	assert.equal(decides[0]?.measure, undefined);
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
	assert.equal(byId("moderation-store-id").textContent, "名稱store-9C-store-9");
	assert.equal(byId("moderation-store-id").tagName, "DIV");
	await click("確認決定");
	assert.equal(decides.length, 0);
	assert.ok(bodyText().includes("請選擇嚴重度"));
	await pick("moderation-severity", ViolationSeverity.MEDIUM);
	await click("確認決定");
	await until(() => decides.length === 1, "DecideCase 的請求");
	const target = decides[0]?.measure?.target;
	assert.ok(
		target?.case === "contentTakedown" &&
			target.value.severity === ViolationSeverity.MEDIUM,
	);
	assert.ok(!("storeId" in (decides[0] ?? {})));
});

for (const [name, patch, offered] of [
	["買家內容只能選隱藏內容", { buyerId: "b-9" }, "hide"],
	["店家內容只能選下架店家內容", { storeId: "store-9" }, "takedown"],
] as const) {
	test(`決定：${name}`, async () => {
		const { transport } = setup(() => kase(patch));
		await open(transport);
		await click("決定");
		await pick("moderation-decision", CaseDecision.VIOLATION);
		const options = [...byId("moderation-action").querySelectorAll("option")]
			.map((o) => o.getAttribute("value"))
			.filter((v) => v === "hide" || v === "takedown");
		assert.deepEqual(options, [offered]);
	});
}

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

const POST_SNAPSHOT = {
	id: "snap-1",
	latestSubmission: { ref: { reportId: "r-new", seq: 0 } },
	content: {
		case: "social" as const,
		value: {
			images: [
				{
					originalAssetId: "asset-1",
					viewUri: "/api/files/admin/social/snapshots/snap-1/images/asset-1",
					repostDetectable: true,
				},
			],
		},
	},
};

async function openPostTakedown(active: boolean) {
	const { transport, decides } = setup(
		() =>
			kase({ target: { kind: SubjectKind.POST, id: "post-1" }, storeId: "7" }),
		() => ({}),
		() => ({ snapshots: [POST_SNAPSHOT], contentTakedownActive: active }),
	);
	await open(transport);
	await click("決定");
	await pick("moderation-decision", CaseDecision.VIOLATION);
	await pick("moderation-action", "takedown");
	await pick("moderation-category", PolicyCategory.SPAM);
	await pick("moderation-severity", ViolationSeverity.LOW);
	await pick("moderation-reason", "廣告洗版");
	return decides;
}

const takedownSpec = (req: DecideCaseRequest | undefined) => {
	const target = req?.measure?.target;
	assert.equal(target?.case, "contentTakedown");
	return target?.case === "contentTakedown" ? target.value : undefined;
};

test("有圖片的貼文下架：要選送出與違規圖片，帶快照版本", async () => {
	const decides = await openPostTakedown(false);
	await click("確認決定");
	assert.equal(decides.length, 0);
	assert.ok(bodyText().includes("請選擇下架依據的送出"));
	await pick("moderation-submission", "r-new:0");
	await click("確認決定");
	assert.equal(decides.length, 0);
	assert.ok(bodyText().includes("請選擇違規圖片，或勾選「沒有違規圖片」。"));
	const box = dom.window.document.querySelector(
		'input[aria-label="違規圖片 1"]',
	);
	assert.ok(box);
	await clickElement(box);
	await click("確認決定");
	await until(() => decides.length === 1, "DecideCase 的請求");
	const spec = takedownSpec(decides[0]);
	assert.equal(spec?.snapshotId, "snap-1");
	assert.equal(spec?.submission?.reportId, "r-new");
	const choice = spec?.violatingImages?.choice;
	assert.equal(choice?.case, "images");
	if (choice?.case !== "images") return;
	assert.deepEqual(choice.value.originalAssetIds, ["asset-1"]);
});

test("內容已有生效中的下架：不顯示違規圖片，也不送選擇", async () => {
	const decides = await openPostTakedown(true);
	assert.ok(!bodyText().includes("沒有違規圖片"));
	await click("確認決定");
	await until(() => decides.length === 1, "DecideCase 的請求");
	assert.equal(takedownSpec(decides[0])?.violatingImages, undefined);
});

function imagesRefused() {
	return new ConnectError("images", Code.InvalidArgument, undefined, [
		{
			desc: BadRequestSchema,
			value: create(BadRequestSchema, {
				fieldViolations: [
					{ field: "measure.content_takedown.violating_images" },
				],
			}),
		},
	]);
}

async function openChangingPostTakedown(active: boolean) {
	let current = active;
	const { transport, decides, reads } = setup(
		() =>
			kase({ target: { kind: SubjectKind.POST, id: "post-1" }, storeId: "7" }),
		() => {
			if (current !== active) return {};
			current = !active;
			throw imagesRefused();
		},
		() => ({ snapshots: [POST_SNAPSHOT], contentTakedownActive: current }),
	);
	await open(transport);
	await click("決定");
	await pick("moderation-decision", CaseDecision.VIOLATION);
	await pick("moderation-action", "takedown");
	await pick("moderation-category", PolicyCategory.SPAM);
	await pick("moderation-severity", ViolationSeverity.LOW);
	await pick("moderation-reason", "廣告洗版");
	return { decides, reads };
}

const imageBox = () =>
	dom.window.document.querySelector('input[aria-label="違規圖片 1"]');

test("載入後別人下架了內容：重讀案件、提示，再送出不帶選擇", async () => {
	const { decides, reads } = await openChangingPostTakedown(false);
	await pick("moderation-submission", "r-new:0");
	const box = imageBox();
	assert.ok(box);
	await clickElement(box);
	await click("確認決定");
	await until(
		() => bodyText().includes("內容已變更，請重新載入後再處理。"),
		"內容變更提示",
	);
	assert.ok(reads() >= 2);
	assert.equal(imageBox(), null);
	await click("確認決定");
	await until(() => decides.length === 2, "第二次請求");
	assert.equal(takedownSpec(decides[1])?.violatingImages, undefined);
});

test("載入後下架被解除：重讀案件、提示，選圖後可以送出", async () => {
	const { decides, reads } = await openChangingPostTakedown(true);
	await click("確認決定");
	await until(
		() => bodyText().includes("內容已變更，請重新載入後再處理。"),
		"內容變更提示",
	);
	assert.ok(reads() >= 2);
	await pick("moderation-submission", "r-new:0");
	const box = imageBox();
	assert.ok(box);
	assert.equal((box as HTMLInputElement).checked, false);
	await clickElement(box);
	await click("確認決定");
	await until(() => decides.length === 2, "第二次請求");
	assert.equal(
		takedownSpec(decides[1])?.violatingImages?.choice.case,
		"images",
	);
});
