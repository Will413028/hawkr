import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import {
	Code,
	createRouterTransport,
	type Transport,
} from "@connectrpc/connect";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import {
	GovernanceNoteSchema,
	MeasureKind,
	SeverityChangeSchema,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import {
	CaseDecision,
	CaseState,
	ModerationAdminService,
	ReportMark,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import {
	RiskGround,
	TerminationGround,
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
	setSearch,
	setValue,
	until,
} from "./fixtures/dom-harness";
import {
	accountReferencesById,
	adminsById,
	storesById,
} from "./fixtures/reference-handlers";
import {
	CASE_ID,
	caseReport,
	kase,
	REPORT_ID,
	STORE_ID,
	T0,
	ts,
	versionConflict,
	withMessage,
} from "./fixtures/report-fixtures";

const Page = requireFromTest("../src/app/admin/moderation/cases/[id]/page")
	.default as unknown;
const { ToastProvider } = requireFromTest("../src/components/UI/Toast") as {
	ToastProvider: unknown;
};
const h = React.createElement;

type Req = Record<string, unknown>;
type Handler = (req: Req) => unknown;

const STORE_READ = {
	store: { id: STORE_ID, accountId: "acc-1" },
	canCreateMeasure: true,
	canCreateTermination: true,
	availableTerminations: [
		{
			ground: TerminationGround.NOTICE,
			explanation: { locale: "zh-TW", message: "三十天後生效。" },
		},
	],
};

function transportWith(
	gov: Record<string, Handler>,
	getStore: () => unknown = () => STORE_READ,
): Transport {
	return createRouterTransport(({ service }) => {
		service(IdentityAdminService, {
			batchGetAccountReferences: accountReferencesById,
			batchGetAdmins: adminsById,
		} as never);
		service(ModerationAdminService, {
			listCaseNotes: () => ({ notes: [] }),
			listCaseInquiries: () => ({ inquiries: [] }),
			listCaseReports: () => ({ reports: [] }),
			listViolations: () => ({ violations: [] }),
			listMeasures: () => ({ measures: [] }),
			...gov,
		} as never);
		service(SellerAdminService, {
			getStore,
			batchGetStores: storesById,
		} as never);
	});
}

let current: { unmount: () => Promise<void> } | undefined;
async function openPage(transport: Transport, options?: { settle?: boolean }) {
	await current?.unmount();
	navigation.params = { id: CASE_ID };
	const m = mount(h(ToastProvider, null, h(Page)), transport);
	current = m;
	await m.render(options);
	return m;
}

const pick = (id: string, value: number | string) =>
	React.act(async () => {
		setValue(byId(id), String(value));
	});

const ACTIONS = [
	"決定",
	"建立措施",
	"建立風險措施",
	"終止合作",
	"詢問賣家",
	"改嚴重度",
];
const actionButtons = () =>
	[...dom.window.document.querySelectorAll(".header-actions button")].map(
		(b) => b.textContent ?? "",
	);

const STORE_CAN = {
	canDecide: true,
};

const STORE_CREATABLE = {
	canCreateMeasure: true,
	creatableMeasureKinds: [
		MeasureKind.WARNING,
		MeasureKind.SUSPENSION,
		MeasureKind.TERMINATION,
	],
};

const ALL_CAN = {
	...STORE_CAN,
	canChangeSeverity: true,
	canCreateInquiry: true,
};

test("讀取中顯示「載入案件中...」；讀取失敗顯示伺服器的句子並可重試", async () => {
	await openPage(transportWith({ getCase: () => new Promise(() => {}) }), {
		settle: false,
	});
	assert.match(bodyText(), /載入案件中\.\.\./u);

	let calls = 0;
	await openPage(
		transportWith({
			getCase: () => {
				calls++;
				if (calls === 1) throw withMessage(Code.NotFound, "找不到這個案件。");
				return { case: kase() };
			},
		}),
	);
	assert.match(bodyText(), /找不到這個案件。/u);
	await click("重試");
	await until(() => bodyText().includes("檢舉案件"), "重試後出現內容");
});

test("案件區塊：嚴重度、處理期限、店家連結；暫停時說明暫停起點", async () => {
	await openPage(
		transportWith({ getCase: () => ({ case: kase({ pausedTime: ts(T0) }) }) }),
	);
	assert.match(bodyText(), /嚴重度高/u);
	assert.match(
		bodyText(),
		/處理期限暫停中（等賣家）（2026\/10\/21 10:00）・自 2026\/10\/18 10:00 起暫停/u,
	);
	assert.ok(
		dom.window.document.querySelector(`a[href="/admin/merchants/${STORE_ID}"]`),
	);
});

test("按鈕只看 can_* 與店家讀取的可用性：全部可以時六個入口都在", async () => {
	await openPage(
		transportWith({
			getCase: () => ({ case: kase(ALL_CAN), ...STORE_CREATABLE }),
		}),
	);
	await until(() => actionButtons().includes("終止合作"), "店家讀完");
	assert.deepEqual(actionButtons(), ACTIONS);
});

test("can_* 全為 false：沒有任何操作入口", async () => {
	await openPage(
		transportWith({
			getCase: () => ({ case: kase({ state: CaseState.OPEN }) }),
			listCaseReports: () => ({ reports: [caseReport({ canMark: false })] }),
		}),
	);
	assert.deepEqual(actionButtons(), []);
	assert.ok(buttonByText("標記") === undefined);
});

test("伺服器沒回可建立的種類就沒有處分入口", async () => {
	await openPage(
		transportWith({
			getCase: () => ({
				case: kase({
					canDecide: true,
					target: { kind: SubjectKind.POST, id: "p-1" },
				}),
			}),
		}),
	);
	assert.deepEqual(actionButtons(), ["決定"]);
});

test("伺服器只回終止合作時只有終止合作；店家讀取失敗可重試", async () => {
	await openPage(
		transportWith({
			getCase: () => ({
				case: kase(STORE_CAN),
				canCreateMeasure: true,
				creatableMeasureKinds: [MeasureKind.TERMINATION],
			}),
		}),
	);
	await until(() => actionButtons().includes("終止合作"), "終止合作");
	assert.deepEqual(actionButtons(), ["決定", "終止合作"]);

	let calls = 0;
	await openPage(
		transportWith(
			{ getCase: () => ({ case: kase(STORE_CAN), ...STORE_CREATABLE }) },
			() => {
				calls++;
				if (calls === 1) throw withMessage(Code.Unavailable, "服務暫時不可用");
				return STORE_READ;
			},
		),
	);
	await until(() => bodyText().includes("服務暫時不可用"), "店家讀取失敗");
	await click("重試");
	await until(() => actionButtons().includes("終止合作"), "重試後出現入口");
});

test("伺服器沒回停權時沒有風險措施入口，建立措施的種類也沒有停權", async () => {
	await openPage(
		transportWith({
			getCase: () => ({
				case: kase(STORE_CAN),
				canCreateMeasure: true,
				creatableMeasureKinds: [MeasureKind.WARNING],
			}),
		}),
	);
	assert.deepEqual(actionButtons(), ["決定", "建立措施"]);
	await click("建立措施");
	const options = [
		...byId("create-violation-measure-kind").querySelectorAll("option"),
	].map((option) => option.textContent);
	assert.deepEqual(options, ["請選擇", "警告"]);
});

test("改嚴重度：帶案件 etag；版本衝突重讀後用新版本重送", async () => {
	const sent: Req[] = [];
	let etag = "c-7";
	await openPage(
		transportWith({
			getCase: () => ({ case: kase({ canChangeSeverity: true, etag }) }),
			changeCaseSeverity: (req) => {
				sent.push(req);
				if (sent.length === 1) {
					etag = "c-8";
					throw versionConflict();
				}
				return { case: kase() };
			},
		}),
	);
	await click("改嚴重度");
	await pick("change-case-severity-value", ViolationSeverity.CRITICAL);
	await pick("change-case-severity-note", "又有人送醫");
	await click("確認修改");
	await until(
		() => bodyText().includes("頁面已重新載入；請確認最新狀態後再操作。"),
		"衝突句",
	);
	await click("確認修改");
	await until(
		() => maybeById("change-case-severity-value") === null,
		"對話框關閉",
	);
	assert.deepEqual(
		sent.map((r) => r.etag),
		["c-7", "c-8"],
	);
	assert.equal(sent[0]?.severity, ViolationSeverity.CRITICAL);
	assert.equal(sent[0]?.note, "又有人送醫");
});

test("內部註記：改嚴重度寫的註記列出改前與改後；新增註記掛在案件", async () => {
	const created: Req[] = [];
	await openPage(
		transportWith({
			getCase: () => ({ case: kase() }),
			listCaseNotes: () => ({
				notes: [
					create(GovernanceNoteSchema, {
						id: "n1",
						body: "又有人送醫",
						createdByAdminId: "9001",
						createTime: ts(T0),
						severityChange: create(SeverityChangeSchema, {
							fromSeverity: ViolationSeverity.HIGH,
							toSeverity: ViolationSeverity.CRITICAL,
						}),
					}),
				],
			}),
			createCaseNote: (req) => {
				created.push(req);
				return { note: { id: "n2" } };
			},
		}),
	);
	await until(() => bodyText().includes("改嚴重度：高 → 嚴重"), "註記列出來");
	await pick("case-note-body", "  已電話聯繫賣家 ");
	await click("新增註記");
	await until(() => created.length === 1, "新增註記");
	assert.equal(created[0]?.caseId, CASE_ID);
	assert.equal(
		(created[0]?.note as { body: string } | undefined)?.body,
		"已電話聯繫賣家",
	);
});

test("標記檢舉：帶案件 etag 設定；已標記的可清除", async () => {
	const sent: Req[] = [];
	let mark: ReportMark | undefined;
	await openPage(
		transportWith({
			getCase: () => ({ case: kase({ etag: "c-3" }) }),
			listCaseReports: () => ({
				reports: [caseReport({ canMark: true, mark, markedByAdminId: "9001" })],
			}),
			markReport: (req) => {
				sent.push(req);
				mark = sent.length === 1 ? ReportMark.DUPLICATE : undefined;
				return { case: kase() };
			},
		}),
	);
	await click("標記");
	assert.ok(
		dom.window.document.querySelector('option[value="clear"]') === null,
	);
	await click("確認標記");
	assert.match(bodyText(), /請選擇標記。/u);
	assert.equal(sent.length, 0);
	await pick("mark-report-choice", ReportMark.DUPLICATE);
	await click("確認標記");
	await until(() => maybeById("mark-report-choice") === null, "對話框關閉");
	await until(
		() => bodyText().includes("重複檢舉 標記 9001@example.com"),
		"標記顯示",
	);
	assert.equal(sent[0]?.etag, "c-3");
	assert.equal(sent[0]?.reportId, REPORT_ID);
	assert.deepEqual(sent[0]?.change, {
		case: "mark",
		value: ReportMark.DUPLICATE,
	});

	await click("標記");
	await pick("mark-report-choice", "clear");
	await click("確認標記");
	await until(() => sent.length === 2, "清除");
	assert.deepEqual(sent[1]?.change, { case: "clear", value: true });
	assert.equal(sent[1]?.etag, "c-3");
});

test("標記遇到版本衝突而重讀後不能再標記：關閉對話框，衝突說明用 toast", async () => {
	let canMark = true;
	await openPage(
		transportWith({
			getCase: () => ({ case: kase() }),
			listCaseReports: () => ({ reports: [caseReport({ canMark })] }),
			markReport: () => {
				canMark = false;
				throw versionConflict();
			},
		}),
	);
	await click("標記");
	await pick("mark-report-choice", ReportMark.ABUSIVE);
	await click("確認標記");
	await until(() => maybeById("mark-report-choice") === null, "對話框關閉");
	await until(() => bodyText().includes("頁面已重新載入"), "衝突說明");
});

test("檢舉的各次送出：類別、訂單、快照編號、附件連結與已清除的附件數", async () => {
	await openPage(
		transportWith({
			listCaseReports: () => ({
				reports: [
					caseReport({
						submissions: [
							{
								seq: 0,
								category: PolicyCategory.FOOD_SAFETY,
								description: "吃了便當之後腹瀉",
								createTime: ts(T0),
								orderNo: "O-1",
								snapshotId: "snap-1",
								evidence: [
									{
										position: 0,
										viewUri: `/api/files/admin/moderation/reports/${REPORT_ID}/submissions/0/evidence/0`,
									},
								],
							},
							{
								seq: 1,
								category: PolicyCategory.FRAUD,
								createTime: ts(T0),
								clearedEvidenceCount: 2,
							},
						],
					}),
				],
			}),
			getCase: () => ({
				case: kase(),
				snapshots: [
					{
						id: "snap-1",
						content: {
							case: "store",
							value: {
								storeId: STORE_ID,
								storeName: "阿里山農場",
								prize: "金牌",
							},
						},
					},
				],
			}),
		}),
	);
	const text = bodyText();
	assert.match(text, /原檢舉・2026\/10\/18 10:00・食品安全・訂單 O-1・快照 1/u);
	assert.match(text, /補充 1・2026\/10\/18 10:00・詐欺或操縱交易/u);
	assert.match(text, /有 2 個附件已超過保留期，檔案已清除。/u);
	assert.match(text, /快照 1・店家・檢舉當下的版本店名阿里山農場/u);
	assert.match(text, /獎項金牌/u);
	const link = [...dom.window.document.querySelectorAll("a")].find(
		(a) => a.textContent === "附件 1",
	);
	assert.equal(
		link?.getAttribute("href"),
		`/api/bff/api/files/admin/moderation/reports/${REPORT_ID}/submissions/0/evidence/0`,
	);
});

const PRODUCT_CASE = {
	canDecide: true,
	target: { kind: SubjectKind.PRODUCT, id: "prod-1" },
};

const PRODUCT_SNAPSHOT = {
	id: "snap-p",
	latestSubmission: {
		ref: { reportId: REPORT_ID, seq: 1 },
		reporter: { case: "reporterBuyerId" as const, value: "b-1" },
		createTime: ts(T0),
	},
	content: {
		case: "product" as const,
		value: {
			snapshot: {
				productId: "prod-1",
				storeId: STORE_ID,
				title: "有問題的便當",
				minPrice: { currencyCode: "TWD", units: BigInt(100) },
				maxPrice: { currencyCode: "TWD", units: BigInt(100) },
				description: [
					{ block: { case: "paragraph" as const, value: "手工便當" } },
				],
				skus: [
					{ option1: "大", price: { currencyCode: "TWD", units: BigInt(100) } },
				],
			},
		},
	},
};

test("商品下架：沒選依據的送出不能送；選了帶 report_id 與 seq，並帶給檢舉人的說明", async () => {
	const sent: Req[] = [];
	await openPage(
		transportWith({
			getCase: () => ({
				case: kase(PRODUCT_CASE),
				snapshots: [PRODUCT_SNAPSHOT],
			}),
			decideCase: (req) => {
				sent.push(req);
				return { case: kase() };
			},
		}),
	);
	assert.match(bodyText(), /商品名稱有問題的便當/u);
	assert.match(bodyText(), /商品描述手工便當/u);
	await click("決定");
	await pick("moderation-decision", CaseDecision.VIOLATION);
	await pick("moderation-action", "takedown");
	await pick("moderation-category", PolicyCategory.FOOD_SAFETY);
	await pick("moderation-reason", "食安");
	await pick("moderation-severity", ViolationSeverity.HIGH);
	await pick("moderation-note", " 已下架 ");
	await click("確認決定");
	assert.match(bodyText(), /請選擇下架依據的送出。/u);
	assert.equal(sent.length, 0);
	const options = [
		...byId<HTMLSelectElement>("moderation-submission").options,
	].map((o) => o.value);
	assert.deepEqual(options, ["", `${REPORT_ID}:1`], "只列有商品快照的送出");
	await pick("moderation-submission", `${REPORT_ID}:1`);
	await click("確認決定");
	await until(() => sent.length === 1, "DecideCase");
	const measure = sent[0]?.measure as {
		target: {
			case: string;
			value: { submission?: { reportId: string; seq: number } };
		};
	};
	assert.equal(measure.target.case, "contentTakedown");
	assert.equal(measure.target.value.submission?.reportId, REPORT_ID);
	assert.equal(measure.target.value.submission?.seq, 1);
	assert.equal(sent[0]?.note, "已下架");
	assert.equal(sent[0]?.etag, "c-1");
});

test("店家案件：沒有認定或措施時說明要先建立措施", async () => {
	await openPage(
		transportWith({
			getCase: () => ({ case: kase({ canDecide: true }) }),
		}),
	);
	await click("決定");
	await pick("moderation-decision", CaseDecision.VIOLATION);
	assert.match(
		bodyText(),
		/店家案件沒有可直接選的措施；請先在本頁建立措施，再回來決定違規。/u,
	);
});

async function createMeasure(open: string, fill: [string, string | number][]) {
	await until(() => buttonByText(open) !== undefined, open);
	await click(open);
	for (const [id, value] of fill) await pick(id, value);
	await click("確認建立");
}

test("建立措施帶 case_id；風險措施不帶案件（案件措施要以違規認定為依據）", async () => {
	const created: Req[] = [];
	await openPage(
		transportWith({
			getCase: () => ({ case: kase(STORE_CAN), ...STORE_CREATABLE }),
			createMeasure: (req) => {
				created.push(req);
				return { measure: { id: "m-new" } };
			},
		}),
	);
	await until(() => buttonByText("建立措施") !== undefined, "建立措施");
	await click("建立措施");
	assert.match(
		bodyText(),
		new RegExp(`這個措施會記為案件 ${CASE_ID} 導出的措施。`, "u"),
	);
	await pick("create-violation-measure-kind", "warning");
	await pick("create-violation-measure-category", PolicyCategory.FRAUD);
	await pick("create-violation-measure-severity", ViolationSeverity.LOW);
	await pick("create-violation-measure-statement", "標示不實");
	await pick("create-violation-measure-note", "屬實");
	await click("確認建立");
	await until(() => created.length === 1, "違規措施");
	assert.equal(created[0]?.caseId, CASE_ID);

	await createMeasure("建立風險措施", [
		["create-measure-ground", RiskGround.FOOD_SAFETY],
		["create-measure-statement", "疑似食物中毒"],
		["create-measure-note", "三人就醫"],
	]);
	await until(() => created.length === 2, "風險措施");
	assert.equal(created[1]?.caseId, "");
});

test("沒有引用認定的終止合作不帶 case_id", async () => {
	const created: Req[] = [];
	await openPage(
		transportWith({
			getCase: () => ({ case: kase(STORE_CAN), ...STORE_CREATABLE }),
			createMeasure: (req) => {
				created.push(req);
				return { measure: { id: "m-new" } };
			},
		}),
	);
	await createMeasure("終止合作", [
		["create-termination-ground", TerminationGround.NOTICE],
		["create-termination-statement", "屢次違規"],
		["create-termination-note", "經主管核准"],
	]);
	await until(() => created.length === 1, "終止");
	assert.equal(created[0]?.caseId, "");
});

test("返回鈕回到案件清單", async () => {
	navigation.pushed.length = 0;
	await openPage(transportWith({ getCase: () => ({ case: kase() }) }));
	const back = dom.window.document.querySelector(".btn-back") as HTMLElement;
	await clickElement(back);
	assert.deepEqual(navigation.pushed, ["/admin/reports"]);

	navigation.pushed.length = 0;
	setSearch("list=tab%3Dclosed%26p%3Dt2");
	await openPage(transportWith({ getCase: () => ({ case: kase() }) }));
	await clickElement(
		dom.window.document.querySelector(".btn-back") as HTMLElement,
	);
	assert.deepEqual(navigation.pushed, ["/admin/reports?tab=closed&p=t2"]);
	setSearch("");
});

test("檢舉分頁：標題用案件的檢舉數，下一頁帶 page_token；深連結翻到含該檢舉的那一頁", async () => {
	const tokens: unknown[] = [];
	const pages = {
		"": { reports: [caseReport({ id: "r-first" })], nextPageToken: "p2" },
		p2: { reports: [caseReport({ id: "r-second" })], nextPageToken: "" },
	};
	const transport = () =>
		transportWith({
			getCase: () => ({ case: kase({ reportCount: BigInt(2) }) }),
			listCaseReports: (req) => {
				tokens.push(req.pageToken);
				return pages[req.pageToken as keyof typeof pages];
			},
		});
	await openPage(transport());
	assert.match(bodyText(), /檢舉（2）/u);
	assert.ok(dom.window.document.getElementById("report-r-second") === null);
	await click("下一頁");
	await until(
		() => dom.window.document.getElementById("report-r-second") !== null,
		"第二頁",
	);
	assert.deepEqual(tokens, ["", "p2"]);

	tokens.length = 0;
	const scrolled: string[] = [];
	(
		dom.window.Element.prototype as unknown as { scrollIntoView: () => void }
	).scrollIntoView = function (this: Element) {
		scrolled.push(this.id);
	};
	dom.window.location.hash = "#report-r-second";
	try {
		await openPage(transport());
		await until(
			() => dom.window.document.getElementById("report-r-second") !== null,
			"深連結",
		);
		await until(() => scrolled.includes("report-r-second"), "捲到該檢舉");
		assert.deepEqual(tokens, ["", "p2"]);
	} finally {
		dom.window.location.hash = "";
	}
});
