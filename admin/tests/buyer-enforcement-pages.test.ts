import assert from "node:assert/strict";
import test from "node:test";
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { createRouterTransport, type Transport } from "@connectrpc/connect";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import {
	MeasureKind,
	MeasureSchema,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import {
	CaseDecision,
	CaseSchema,
	CaseState,
	ModerationAdminService,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import {
	type ReviewQueueItem,
	ReviewQueueItemKind,
	ReviewQueueItemSchema,
} from "@hawkr/api/gen/hawkr/admin/reviewqueue/v1alpha1/review_queue_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { ReportTargetKind } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import {
	MeasureBasis,
	MeasureRequestKind,
	MeasureRequestState,
	MeasureState,
	ViolationSeverity,
	ViolationStatus,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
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

const page = (path: string) => requireFromTest(path).default as unknown;
const Members = page("../src/app/admin/members/page");
const Buyer = page("../src/app/admin/members/[id]/page");
const CasePage = page("../src/app/admin/moderation/cases/[id]/page");
const MeasurePage = page("../src/app/admin/measures/[id]/page");
const MeasureList = page("../src/app/admin/measures/page");
const { ToastProvider } = requireFromTest("../src/components/UI/Toast") as {
	ToastProvider: unknown;
};
const { itemHref } = requireFromTest("../src/app/admin/queue/queue-item") as {
	itemHref: (item: ReviewQueueItem) => string | undefined;
};
const h = React.createElement;
const LATER = Date.UTC(2099, 0, 1);

type Req = Record<string, unknown>;
type Handlers = Record<string, (req: Req) => unknown>;

function transportOf(moderation: Handlers, identity: Handlers = {}): Transport {
	return createRouterTransport(({ service }) => {
		service(ModerationAdminService, {
			listCaseNotes: () => ({ notes: [] }),
			listCaseInquiries: () => ({ inquiries: [] }),
			listMeasureNotes: () => ({ notes: [] }),
			listMeasures: () => ({ measures: [] }),
			listCases: () => ({ cases: [] }),
			...moderation,
		} as never);
		service(IdentityAdminService, identity as never);
	});
}

let mounted: { unmount: () => Promise<void> } | undefined;
async function open(
	component: unknown,
	transport: Transport,
	params: Record<string, string> = {},
) {
	await mounted?.unmount();
	navigation.params = params;
	const m = mount(h(ToastProvider, null, h(component)), transport);
	mounted = m;
	await m.render();
}

const pick = (id: string, value: number | string) =>
	React.act(async () => {
		setValue(byId(id), String(value));
	});

const links = () =>
	[...dom.window.document.querySelectorAll("a")].map((a) =>
		a.getAttribute("href"),
	);

const optionTexts = (id: string) =>
	[...byId(id).querySelectorAll("option")].map((o) => o.textContent);

test("買家管理：受限中與停權中分頁籤讀 ListEnforcedBuyers，換頁寫進網址，不帶關鍵字與角色", async () => {
	navigation.search = "";
	const enforced: Req[] = [];
	const accounts: Req[] = [];
	await open(
		Members,
		createRouterTransport(({ service }) => {
			service(ModerationAdminService, {
				listEnforcedBuyers: (req: Req) => {
					enforced.push(req);
					return {
						totalCount: BigInt(25),
						nextPageToken: req.pageToken === "" ? "n2" : "",
						buyers: [
							{
								buyerId: "b-1",
								accountId: "a-1",
								measures: [
									{ measureId: "m-1", kind: MeasureKind.BUYER_RESTRICTION },
								],
							},
						],
					};
				},
			} as never);
			service(IdentityAdminService, {
				listAccounts: (req: Req) => {
					accounts.push(req);
					return { accounts: [{ id: "a-9" }], totalSize: 1 };
				},
			} as never);
		}),
	);
	await until(() => links().includes("/admin/members/a-9"), "全部會員");
	await click("受限中");
	await until(() => bodyText().includes("限制買家功能・直到解除"), "受限清單");
	assert.deepEqual(enforced[0]?.kinds, [MeasureKind.BUYER_RESTRICTION]);
	assert.equal(dom.window.document.querySelector("input"), null);
	assert.equal(navigation.search, "tab=restricted");
	assert.ok(links().includes("/admin/members/a-1?list=tab%3Drestricted"));
	assert.ok(bodyText().includes("第 1 / 3 頁"));
	const next = [...dom.window.document.querySelectorAll("button")].find((b) =>
		b.textContent?.includes("下一頁"),
	) as HTMLButtonElement;
	await clickElement(next);
	await until(() => enforced.at(-1)?.pageToken === "n2", "第二頁");
	assert.equal(navigation.search, "tab=restricted&p=n2");
	await click("停權中");
	await until(
		() =>
			(enforced.at(-1)?.kinds as number[] | undefined)?.[0] ===
			MeasureKind.ACCOUNT_SUSPENSION,
		"停權清單",
	);
	assert.equal(enforced.at(-1)?.pageToken, "");
	assert.equal(accounts.length, 1);
	navigation.search = "";
});

function buyerTransport(
	kinds: MeasureKind[],
	created: Req[],
	seen: Req[] = [],
): Transport {
	return transportOf(
		{
			listMeasures: (req) => {
				seen.push(req);
				return { measures: [] };
			},
			createMeasure: (req) => {
				created.push(req);
				return { measure: { id: "m-new" } };
			},
		},
		{
			getAccount: () => ({
				account: { id: "a-1", suspended: false },
				buyerId: "b-1",
				buyerRestricted: true,
				creatableMeasureKinds: kinds,
			}),
		},
	);
}

test("買家詳情：以 buyer_id 讀處分；伺服器沒回停權時選單沒有停權", async () => {
	const seen: Req[] = [];
	await open(
		Buyer,
		buyerTransport(
			[MeasureKind.WARNING, MeasureKind.BUYER_RESTRICTION],
			[],
			seen,
		),
		{ id: "a-1" },
	);
	await until(() => seen.length === 2, "生效中與歷史");
	assert.ok(seen.every((req) => req.buyerId === "b-1"));
	assert.ok(seen.some((req) => req.state === MeasureState.ACTIVE));
	assert.ok(bodyText().includes("受限中"));
	await click("建立處分");
	assert.deepEqual(optionTexts("create-buyer-measure-kind"), [
		"請選擇",
		"警告",
		"限制買家功能",
	]);
});

test("買家詳情：沒有可建立的種類就沒有建立處分", async () => {
	await open(Buyer, buyerTransport([], []), { id: "a-1" });
	await until(() => bodyText().includes("目前狀態"), "詳情");
	assert.equal(buttonByText("建立處分"), undefined);
});

test("買家處分：期間沒選不能送出；直到解除帶 until_lifted，指定到期帶 end_time", async () => {
	const created: Req[] = [];
	await open(Buyer, buyerTransport([MeasureKind.ACCOUNT_SUSPENSION], created), {
		id: "a-1",
	});
	const fill = async () => {
		await until(() => buttonByText("建立處分") !== undefined, "建立處分");
		await click("建立處分");
		await pick("create-buyer-measure-kind", MeasureKind.ACCOUNT_SUSPENSION);
		await pick("create-buyer-measure-category", PolicyCategory.FRAUD);
		await pick("create-buyer-measure-severity", ViolationSeverity.LOW);
		await pick("create-buyer-measure-statement", "詐騙");
	};
	await fill();
	await click("確認建立");
	assert.ok(bodyText().includes("請選擇期限。"));
	assert.equal(created.length, 0);
	await pick("create-buyer-measure-period", "until");
	await click("確認建立");
	assert.ok(bodyText().includes("請填寫到期時間。"));
	assert.equal(created.length, 0);
	await pick("create-buyer-measure-period", "lifted");
	await click("確認建立");
	await until(() => created.length === 1, "直到解除");
	const spec = (req: Req | undefined) => {
		const measure = req?.measure as {
			value: { kind: { case: string; value: { period: unknown } } };
		};
		return measure.value.kind;
	};
	assert.deepEqual(created[0]?.subject, { case: "buyerId", value: "b-1" });
	assert.equal(created[0]?.caseId, "");
	assert.equal(spec(created[0]).case, "suspension");
	assert.deepEqual(spec(created[0]).value.period, {
		case: "untilLifted",
		value: true,
	});
	await until(() => maybeById("create-buyer-measure-kind") === null, "關閉");
	await fill();
	await pick("create-buyer-measure-period", "until");
	await pick("create-buyer-measure-end-time", "2099-01-01T00:00");
	await click("確認建立");
	await until(() => created.length === 2, "指定到期");
	assert.equal(
		(spec(created[1]).value.period as { case: string }).case,
		"endTime",
	);
});

function caseOf(patch: MessageInitShape<typeof CaseSchema>) {
	return create(CaseSchema, {
		id: "c-1",
		target: { kind: ReportTargetKind.BUYER, id: "b-1" },
		state: CaseState.OPEN,
		buyerId: "b-1",
		etag: "e-1",
		...patch,
	} as MessageInitShape<typeof CaseSchema>);
}

test("案件頁：買家欄依 account_id 連到買家詳情，沒有就是純文字；直接下處分帶案件", async () => {
	const created: Req[] = [];
	const getCase = (patch: MessageInitShape<typeof CaseSchema>) =>
		transportOf({
			getCase: () => ({ case: caseOf(patch) }),
			createMeasure: (req) => {
				created.push(req);
				return { measure: { id: "m-new" } };
			},
		});
	await open(CasePage, getCase({}), { id: "c-1" });
	assert.ok(!links().some((href) => href?.startsWith("/admin/members/")));
	assert.equal(buttonByText("建立處分"), undefined);

	await open(
		CasePage,
		getCase({
			accountId: "a-1",
			canCreateMeasure: true,
			creatableMeasureKinds: [MeasureKind.WARNING],
		}),
		{ id: "c-1" },
	);
	assert.ok(links().includes("/admin/members/a-1"));
	await click("建立處分");
	await pick("create-buyer-measure-kind", MeasureKind.WARNING);
	await pick("create-buyer-measure-category", PolicyCategory.FRAUD);
	await pick("create-buyer-measure-severity", ViolationSeverity.LOW);
	await pick("create-buyer-measure-statement", "詐騙");
	await click("確認建立");
	await until(() => created.length === 1, "案件處分");
	assert.equal(created[0]?.caseId, "c-1");
});

test("案件頁：can_create_measure 為 false 時不看種類清單", async () => {
	await open(
		CasePage,
		transportOf({
			getCase: () => ({
				case: caseOf({
					canDecide: true,
					creatableMeasureKinds: [MeasureKind.WARNING],
				}),
			}),
		}),
		{ id: "c-1" },
	);
	assert.equal(buttonByText("建立處分"), undefined);
});

test("案件頁：裁定隱藏的申覆送 request_id，不帶 etag", async () => {
	const decided: Req[] = [];
	const finding = (canDecideAppeal: boolean) => ({
		id: "f-1",
		status: ViolationStatus.ENFORCED,
		hiddenContent: true,
		canDecideAppeal,
		appeal: {
			id: "req-1",
			kind: MeasureRequestKind.APPEAL,
			state: MeasureRequestState.PENDING,
			reason: "這不是廣告",
		},
	});
	const at = (canDecide: boolean) =>
		transportOf({
			getCase: () => ({
				case: caseOf({ state: CaseState.CLOSED }),
				findings: [finding(canDecide)],
			}),
			decideAppeal: (req) => {
				decided.push(req);
				return {};
			},
		});
	await open(CasePage, at(false), { id: "c-1" });
	assert.ok(bodyText().includes("這不是廣告"));
	assert.equal(buttonByText("裁定申覆"), undefined);

	await open(CasePage, at(true), { id: "c-1" });
	await click("裁定申覆");
	assert.ok(bodyText().includes("裁定理由（買家看得到）"));
	const radio = dom.window.document.querySelectorAll('input[type="radio"]')[0];
	await clickElement(radio as Element);
	await pick("decide-measure-request-reason", "同意");
	await click("確認裁定");
	await until(() => decided.length === 1, "裁定");
	assert.equal(decided[0]?.requestId, "req-1");
	assert.equal(decided[0]?.decision, MeasureRequestState.ACCEPTED);
	assert.equal(decided[0]?.etag, "");
	assert.equal(decided[0]?.revokeFindings, false);
});

function buyerMeasure(patch: MessageInitShape<typeof MeasureSchema> = {}) {
	return create(MeasureSchema, {
		id: "m-1",
		buyerId: "b-1",
		accountId: "a-1",
		kind: MeasureKind.BUYER_RESTRICTION,
		basis: MeasureBasis.VIOLATION,
		state: MeasureState.ACTIVE,
		statement: "洗版",
		endTime: timestampFromMs(LATER),
		etag: "m-etag",
		...patch,
	} as MessageInitShape<typeof MeasureSchema>);
}

test("措施頁：買家措施連到買家詳情；can_* 為 false 不顯示裁定且修改與撤銷停用", async () => {
	await open(
		MeasurePage,
		transportOf({ getMeasure: () => ({ measure: buyerMeasure() }) }),
		{ id: "m-1" },
	);
	assert.ok(links().includes("/admin/members/a-1"));
	assert.ok(!links().some((href) => href?.startsWith("/admin/merchants/")));
	assert.ok(bodyText().includes("給買家的理由"));
	assert.equal(buttonByText("裁定申覆"), undefined);
	assert.equal(buttonByText("修改")?.disabled, true);
	assert.equal(buttonByText("撤銷")?.disabled, true);
});

test("措施頁：買家措施改成直到解除只送 end_time 欄位遮罩、不帶結束時間", async () => {
	const updates: Req[] = [];
	await open(
		MeasurePage,
		transportOf({
			getMeasure: () => ({
				measure: buyerMeasure({ canExtend: true, canShorten: true }),
			}),
			updateMeasure: (req) => {
				updates.push(req);
				return {};
			},
		}),
		{ id: "m-1" },
	);
	await click("修改");
	await pick("update-measure-period", "lifted");
	await click("確認修改");
	await until(() => updates.length === 1, "改期");
	const sent = updates[0] as {
		measure: { etag: string; endTime?: unknown };
		updateMask: { paths: string[] };
	};
	assert.deepEqual(sent.updateMask.paths, ["end_time"]);
	assert.equal(sent.measure.etag, "m-etag");
	assert.equal(sent.measure.endTime, undefined);
});

test("措施頁：直到解除的買家措施改成指定到期送 end_time", async () => {
	const updates: Req[] = [];
	await open(
		MeasurePage,
		transportOf({
			getMeasure: () => ({
				measure: buyerMeasure({ endTime: undefined, canShorten: true }),
			}),
			updateMeasure: (req) => {
				updates.push(req);
				return {};
			},
		}),
		{ id: "m-1" },
	);
	assert.ok(bodyText().includes("直到解除"));
	await click("修改");
	assert.equal(buttonByText("確認修改")?.disabled, true);
	await pick("update-measure-period", "until");
	await pick("update-measure-end-time", "2099-01-01T00:00");
	await click("確認修改");
	await until(() => updates.length === 1, "改期");
	assert.ok((updates[0] as { measure: { endTime?: unknown } }).measure.endTime);
});

test("措施頁：買家措施的撤銷與裁定申覆帶 etag", async () => {
	const revoked: Req[] = [];
	const decided: Req[] = [];
	const transport = transportOf({
		getMeasure: () => ({
			measure: buyerMeasure({
				canRevoke: true,
				canDecideAppeal: true,
				requests: [
					{
						id: "req-2",
						kind: MeasureRequestKind.APPEAL,
						state: MeasureRequestState.PENDING,
					},
				],
			}),
		}),
		revokeMeasure: (req) => {
			revoked.push(req);
			return {};
		},
		decideAppeal: (req) => {
			decided.push(req);
			return {};
		},
	});
	await open(MeasurePage, transport, { id: "m-1" });
	await click("撤銷");
	await pick("revoke-measure-reason", 1);
	await click("確認撤銷");
	await until(() => revoked.length === 1, "撤銷");
	assert.equal(revoked[0]?.etag, "m-etag");
	assert.equal(revoked[0]?.id, "m-1");

	await click("裁定申覆");
	await clickElement(
		dom.window.document.querySelectorAll('input[type="radio"]')[1] as Element,
	);
	await pick("decide-measure-request-reason", "理由成立");
	await click("確認裁定");
	await until(() => decided.length === 1, "裁定");
	assert.equal(decided[0]?.requestId, "req-2");
	assert.equal(decided[0]?.etag, "m-etag");
	assert.equal(decided[0]?.decision, MeasureRequestState.REJECTED);
});

test("措施列表：買家措施的對象是買家", async () => {
	await open(
		MeasureList,
		transportOf({ listMeasures: () => ({ measures: [buyerMeasure()] }) }),
	);
	await until(() => bodyText().includes("買家 b-1"), "列");
});

test("申覆待辦：措施的申覆連措施頁，隱藏的申覆連案件頁", () => {
	const item = (subject: unknown) =>
		create(ReviewQueueItemSchema, {
			kind: ReviewQueueItemKind.MEASURE_APPEAL,
			subject,
		} as MessageInitShape<typeof ReviewQueueItemSchema>);
	assert.equal(
		itemHref(
			item({
				case: "measureRequest",
				value: { measureId: "m-1", requestId: "r" },
			}),
		),
		"/admin/measures/m-1",
	);
	assert.equal(
		itemHref(item({ case: "moderationCaseId", value: "c-1" })),
		"/admin/moderation/cases/c-1",
	);
});

test("決定對話框：伺服器沒回停權時處置沒有停權", async () => {
	await open(
		CasePage,
		transportOf({
			getCase: () => ({
				case: caseOf({
					canDecide: true,
					creatableMeasureKinds: [
						MeasureKind.WARNING,
						MeasureKind.BUYER_RESTRICTION,
					],
				}),
			}),
		}),
		{ id: "c-1" },
	);
	await click("決定");
	await pick("moderation-decision", CaseDecision.VIOLATION);
	assert.deepEqual(optionTexts("moderation-action"), [
		"請選擇",
		"警告買家",
		"限制買家功能",
	]);
});
