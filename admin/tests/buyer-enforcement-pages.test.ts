import assert from "node:assert/strict";
import test from "node:test";
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { createRouterTransport, type Transport } from "@connectrpc/connect";
import { createConnectQueryKey } from "@connectrpc/connect-query";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import {
	MeasureKind,
	MeasureSchema,
	ViolationStatus,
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
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import {
	MeasureBasis,
	MeasureRequestKind,
	MeasureRequestState,
	MeasureState,
	ViolationSeverity,
} from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import { ActorKind } from "@hawkr/api/gen/hawkr/social/v1alpha1/social_pb";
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
} from "./fixtures/reference-handlers";

const page = (path: string) => requireFromTest(path).default as unknown;
const Members = page("../src/app/admin/members/page");
const Buyer = page("../src/app/admin/members/[id]/page");
const CasePage = page("../src/app/admin/moderation/cases/[id]/page");
const MeasurePage = page("../src/app/admin/measures/[id]/page");
const MeasureList = page("../src/app/admin/measures/page");
const Reports = page("../src/app/admin/reports/page");
const History = page("../src/app/admin/merchants/[id]/MeasureHistoryCard");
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
			listCaseReports: () => ({ reports: [] }),
			listMeasureNotes: () => ({ notes: [] }),
			listMeasures: () => ({ measures: [] }),
			listCases: () => ({ cases: [] }),
			...moderation,
		} as never);
		service(IdentityAdminService, {
			batchGetAccountReferences: accountReferencesById,
			batchGetAdmins: adminsById,
			...identity,
		} as never);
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
	return m;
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
						totalSize: 25,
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
				batchGetAccountReferences: accountReferencesById,
			} as never);
		}),
	);
	await until(() => links().includes("/admin/members/a-9"), "全部會員");
	await click("受限中");
	await until(() => bodyText().includes("限制買家功能・直到解除"), "受限清單");
	assert.deepEqual(enforced[0]?.kinds, [MeasureKind.BUYER_RESTRICTION]);
	assert.ok(dom.window.document.querySelector("input") === null);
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
				account: { id: "a-1", suspended: false, buyerId: "b-1" },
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
	assert.ok(buttonByText("建立處分") === undefined);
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
		target: { kind: SubjectKind.BUYER, id: "b-1" },
		state: CaseState.OPEN,
		buyerId: "b-1",
		etag: "e-1",
		...patch,
	} as MessageInitShape<typeof CaseSchema>);
}

test("案件頁：買家欄依 account_id 連到買家詳情，沒有就是純文字；直接下處分帶案件", async () => {
	const created: Req[] = [];
	const getCase = (
		patch: MessageInitShape<typeof CaseSchema>,
		creatable: MeasureKind[] = [],
	) =>
		transportOf({
			getCase: () => ({
				case: caseOf(patch),
				canCreateMeasure: creatable.length > 0,
				creatableMeasureKinds: creatable,
			}),
			createMeasure: (req) => {
				created.push(req);
				return { measure: { id: "m-new" } };
			},
		});
	await open(CasePage, getCase({}), { id: "c-1" });
	assert.ok(!links().some((href) => href?.startsWith("/admin/members/")));
	assert.ok(buttonByText("建立處分") === undefined);

	await open(CasePage, getCase({ accountId: "a-1" }, [MeasureKind.WARNING]), {
		id: "c-1",
	});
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
				case: caseOf({ canDecide: true }),
				creatableMeasureKinds: [MeasureKind.WARNING],
			}),
		}),
		{ id: "c-1" },
	);
	assert.ok(buttonByText("建立處分") === undefined);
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
	assert.ok(buttonByText("裁定申覆") === undefined);
	assert.equal(buttonByText("修改")?.disabled, true);
	assert.equal(buttonByText("撤銷")?.disabled, true);
});

test("措施頁：選定的違規圖片都判定沒有問題時提示檢查是否解除", async () => {
	const warning = "選定的違規圖片都已判定沒有問題，請檢查這個處分是否要解除。";
	for (const violatingImagesCleared of [true, false]) {
		await open(
			MeasurePage,
			transportOf({
				getMeasure: () => ({
					measure: buyerMeasure({}),
					violatingImagesCleared,
				}),
			}),
			{ id: "m-1" },
		);
		assert.equal(bodyText().includes(warning), violatingImagesCleared);
	}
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
	const { queryClient } = await open(MeasurePage, transport, { id: "m-1" });
	const elsewhere = [
		IdentityAdminService.method.getAccount,
		ModerationAdminService.method.listEnforcedBuyers,
		ModerationAdminService.method.getCase,
		ModerationAdminService.method.listCases,
	].map((schema) =>
		createConnectQueryKey({
			schema: schema as typeof ModerationAdminService.method.listCases,
			transport,
			input: {},
			cardinality: "finite",
		}),
	);
	for (const key of elsewhere) queryClient.setQueryData(key, {} as never);
	await click("撤銷");
	await pick("revoke-measure-reason", 1);
	await click("確認撤銷");
	await until(() => revoked.length === 1, "撤銷");
	assert.equal(revoked[0]?.etag, "m-etag");
	assert.equal(revoked[0]?.id, "m-1");
	await until(
		() =>
			elsewhere.every(
				(key) => queryClient.getQueryState(key)?.isInvalidated === true,
			),
		"買家與案件的查詢失效",
	);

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
	await until(() => bodyText().includes("買家 名稱b-1"), "列");
});

test("措施列表：買家內容下架寫隱藏內容", async () => {
	await open(
		MeasureList,
		transportOf({
			listMeasures: () => ({
				measures: [
					buyerMeasure({
						kind: MeasureKind.CONTENT_TAKEDOWN,
						endTime: undefined,
					}),
				],
			}),
		}),
	);
	await until(() => bodyText().includes("買家 名稱b-1"), "列");
	const rows = dom.window.document.querySelector("tbody")?.textContent ?? "";
	assert.ok(rows.includes("隱藏內容"), rows);
	assert.ok(!rows.includes("下架內容"), rows);
});

test("申覆待辦：措施的申覆連措施頁", () => {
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
});

test("決定對話框：伺服器沒回停權時處置沒有停權", async () => {
	await open(
		CasePage,
		transportOf({
			getCase: () => ({
				case: caseOf({ canDecide: true }),
				canCreateMeasure: true,
				creatableMeasureKinds: [
					MeasureKind.WARNING,
					MeasureKind.BUYER_RESTRICTION,
				],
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

const previousButton = () =>
	[...dom.window.document.querySelectorAll("button")].find((b) =>
		b.textContent?.includes("上一頁"),
	) as HTMLButtonElement | undefined;

test("換頁後空掉的頁面仍有上一頁，也不說整份清單是空的", async () => {
	navigation.search = "tab=restricted&p=n2";
	await open(
		Members,
		transportOf({
			listEnforcedBuyers: () => ({ buyers: [], totalSize: 10 }),
		}),
	);
	await until(() => bodyText().includes("這一頁沒有資料"), "買家空頁");
	assert.ok(!bodyText().includes("沒有受限中的買家"));
	assert.ok(bodyText().includes("第 2 / 2 頁"));
	assert.equal(previousButton()?.disabled, false);
	await clickElement(previousButton() as Element);
	assert.equal(navigation.search, "tab=restricted");

	navigation.search = "p=n2";
	await open(Reports, transportOf({}));
	await until(() => bodyText().includes("這一頁沒有資料"), "案件空頁");
	assert.ok(!bodyText().includes("沒有符合條件的案件"));
	assert.equal(previousButton()?.disabled, false);
	navigation.search = "";
});

test("買家管理：搜尋字只留在頁面狀態，不寫進網址與詳情連結", async () => {
	navigation.search = "";
	const accounts: Req[] = [];
	await open(
		Members,
		transportOf(
			{},
			{
				listAccounts: (req) => {
					accounts.push(req);
					return {
						accounts: [{ id: "a-1" }],
						totalSize: 25,
						nextPageToken: req.pageToken === "" ? "n2" : "",
					};
				},
			},
		),
	);
	await until(() => links().includes("/admin/members/a-1"), "清單");
	await React.act(async () => {
		setValue(
			dom.window.document.querySelector("input") as HTMLInputElement,
			"buyer@example.com",
		);
	});
	await clickElement(
		dom.window.document.querySelector(".btn-search") as Element,
	);
	await until(() => accounts.at(-1)?.email === "buyer@example.com", "搜尋");
	const next = [...dom.window.document.querySelectorAll("button")].find((b) =>
		b.textContent?.includes("下一頁"),
	) as HTMLButtonElement;
	await until(() => !next.disabled, "下一頁可按");
	await clickElement(next);
	await until(() => accounts.at(-1)?.pageToken === "n2", "搜尋結果第二頁");
	assert.equal(accounts.at(-1)?.email, "buyer@example.com");
	assert.ok(!navigation.replaced.join(" ").includes("example"));
	assert.equal(navigation.search, "");
	assert.ok(links().includes("/admin/members/a-1"));
});

test("賣家詳情頁的措施歷史用 accountId 加 STORE 查，不列買家處分", async () => {
	const seen: Req[] = [];
	await mounted?.unmount();
	const m = mount(
		h(History as never, { accountId: "a-1" } as never),
		transportOf({
			listMeasures: (req) => {
				seen.push(req);
				return { measures: [] };
			},
		}),
	);
	mounted = m;
	await m.render();
	await until(() => seen.length > 0, "措施歷史");
	assert.equal(seen[0]?.accountId, "a-1");
	assert.equal(seen[0]?.subjectKind, ActorKind.STORE);
});

test("案件與檢舉列表：清除的快照才說內容已清除，沒有文字的說沒有文字內容", async () => {
	navigation.search = "";
	const row = (id: string, targetSnapshotCleared: boolean) => ({
		id,
		caseId: id,
		target: { kind: SubjectKind.PRODUCT, id },
		targetSummary: "",
		targetSnapshotCleared,
	});
	const transport = transportOf({
		listCases: () => ({ cases: [row("c-1", true), row("c-2", false)] }),
		listReports: () => ({ reports: [row("r-1", true), row("r-2", false)] }),
	});
	for (const search of ["", "tab=reports"]) {
		navigation.search = search;
		await open(Reports, transport);
		await until(() => bodyText().includes("沒有文字內容"), search);
		assert.equal(bodyText().split("內容已清除").length, 2);
		assert.equal(bodyText().split("沒有文字內容").length, 2);
	}
	navigation.search = "";
});

test("措施頁：買家內容下架寫隱藏內容，接受申覆是恢復內容並帶 etag", async () => {
	const decided: Req[] = [];
	await open(
		MeasurePage,
		transportOf({
			getMeasure: () => ({
				measure: buyerMeasure({
					kind: MeasureKind.CONTENT_TAKEDOWN,
					state: MeasureState.ISSUED,
					endTime: undefined,
					canDecideAppeal: true,
					requests: [
						{
							id: "req-3",
							kind: MeasureRequestKind.APPEAL,
							state: MeasureRequestState.PENDING,
						},
					],
				}),
			}),
			decideAppeal: (req) => {
				decided.push(req);
				return {};
			},
		}),
		{ id: "m-1" },
	);
	assert.ok(bodyText().includes("隱藏內容"));
	assert.ok(!bodyText().includes("下架內容"));
	await click("裁定申覆");
	assert.ok(bodyText().includes("接受（撤銷隱藏）"));
	await clickElement(
		dom.window.document.querySelectorAll('input[type="radio"]')[0] as Element,
	);
	await pick("decide-measure-request-reason", "同意");
	await click("確認裁定");
	await until(() => decided.length === 1, "裁定");
	assert.equal(decided[0]?.requestId, "req-3");
	assert.equal(decided[0]?.etag, "m-etag");
});
