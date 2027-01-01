import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import {
	Code,
	ConnectError,
	createRouterTransport,
	type Transport,
} from "@connectrpc/connect";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import {
	CaseInquiryKind,
	CaseInquiryReplyChannel,
	CaseInquirySchema,
	CaseInquiryState,
	CaseInquiryWithdrawCause,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/case_inquiry_pb";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { DeadlineSchema } from "@hawkr/api/gen/hawkr/common/v1alpha1/deadline_pb";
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
import {
	accountReferencesById,
	adminsById,
	storesById,
} from "./fixtures/reference-handlers";
import {
	CASE_ID,
	kase,
	STORE_ID,
	T0,
	ts,
	withMessage,
} from "./fixtures/report-fixtures";

const Page = requireFromTest("../src/app/admin/moderation/cases/[id]/page")
	.default as unknown;
const ReplyDialog = requireFromTest(
	"../src/app/admin/moderation/cases/[id]/RecordInquiryReplyDialog",
).default as unknown;
const h = React.createElement;
const { ToastProvider } = requireFromTest("../src/components/UI/Toast") as {
	ToastProvider: unknown;
};

type Req = Record<string, unknown>;
type Handler = (req: Req) => unknown;

function transportWith(gov: Record<string, Handler>): Transport {
	return createRouterTransport(({ service }) => {
		service(IdentityAdminService, {
			batchGetAccountReferences: accountReferencesById,
			batchGetAdmins: adminsById,
		} as never);
		service(ModerationAdminService, {
			listCaseNotes: () => ({ notes: [] }),
			listCaseReports: () => ({ reports: [] }),
			listCaseInquiries: () => ({ inquiries: [] }),
			...gov,
		} as never);
		service(SellerAdminService, {
			getStore: () => ({ store: { id: STORE_ID, accountId: "acc-1" } }),
			batchGetStores: storesById,
		} as never);
	});
}

let current: { unmount: () => Promise<void> } | undefined;
async function openPage(transport: Transport) {
	await current?.unmount();
	navigation.params = { id: CASE_ID };
	const m = mount(h(ToastProvider, null, h(Page)), transport);
	current = m;
	await m.render();
	return m;
}

const UUID_V4 =
	/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/u;

const INQUIRY_ID = "0190b000-0000-7000-8000-0000000000a1";

function inquiry(
	patch: Parameters<typeof create<typeof CaseInquirySchema>>[1],
) {
	return create(CaseInquirySchema, {
		id: INQUIRY_ID,
		caseId: CASE_ID,
		storeId: STORE_ID,
		kind: CaseInquiryKind.RECORDS,
		message: "請提供進貨紀錄",
		createTime: ts(T0),
		createdByAdminId: "9001",
		replyDeadline: create(DeadlineSchema, {
			startTime: ts(T0),
			dueTime: ts(new Date(T0.getTime() + 3 * 86400000)),
		}),
		state: CaseInquiryState.OPEN,
		replyEvidenceMax: 5,
		...patch,
	});
}

const plain = (value: unknown) =>
	JSON.parse(
		JSON.stringify(value, (key, v) => (key === "$typeName" ? undefined : v)),
	);

const footerButton = (text: string) =>
	[...dom.window.document.querySelectorAll(".modal-footer button")].find(
		(b) => b.textContent === text,
	) as HTMLElement | undefined;

async function submit(text: string) {
	const button = footerButton(text);
	assert.ok(button, `找不到對話框的按鈕「${text}」`);
	await React.act(async () => {
		button.click();
	});
}

const fill = (id: string, value: string) =>
	React.act(async () => {
		setValue(byId(id), value);
	});

test("詢問區塊：固定說明、空狀態、每筆一張卡（{種類}・{狀態}、建立、期限、說明）；按鈕只看 can_*", async () => {
	await openPage(
		transportWith({
			getCase: () => ({ case: kase({ canCreateInquiry: true }) }),
		}),
	);
	assert.match(bodyText(), /詢問賣家/u);
	assert.match(
		bodyText(),
		/詢問只寫你轉述的內容，不要附上檢舉原文或檢舉人的資料。/u,
	);
	assert.doesNotMatch(bodyText(), /賣家端的畫面上線前/u);
	assert.match(bodyText(), /還沒有詢問/u);
	assert.ok(buttonByText("詢問賣家"), "頁首按鈕");

	await openPage(
		transportWith({
			getCase: () => ({ case: kase({}) }),
			listCaseReports: () => ({ reports: [] }),
			listCaseInquiries: () => ({
				inquiries: [
					inquiry({ canRecordReply: true, canWithdraw: true }),
					inquiry({
						id: "i-2",
						kind: CaseInquiryKind.EXPLANATION,
						state: CaseInquiryState.WITHDRAWN,
						withdrawCause: CaseInquiryWithdrawCause.CASE_CLOSED,
						withdrawTime: ts(T0),
						replyDeadline: undefined,
					}),
				],
			}),
		}),
	);
	assert.ok(
		buttonByText("詢問賣家") === undefined,
		"沒有 can_create_inquiry 就沒有頁首按鈕",
	);
	assert.match(bodyText(), /提供紀錄・等賣家回覆/u);
	assert.match(bodyText(), /請說明・已撤回/u);
	assert.match(bodyText(), /請提供進貨紀錄/u);
	assert.equal(
		dom.window.document.querySelectorAll("[data-inquiry-id]").length,
		2,
	);
	assert.equal(buttonsText("記下回覆").length, 1, "只有第一筆能記回覆");
	assert.equal(buttonsText("撤回").length, 1);
	assert.match(bodyText(), /已於 2026\/10\/18 10:00 撤回（案件結案時撤回）/u);
	assert.match(
		bodyText(),
		/結案或撤回之後才收到的回覆，請寫在案件的內部註記。/u,
	);
	assert.match(bodyText(), /期限(剩|已逾期) /u, "OPEN 的期限用相對時間");
	assert.match(
		bodyText(),
		/請說明・已撤回.*期限-給賣家的說明/u,
		"不是 OPEN 沒有期限",
	);
});

function buttonsText(text: string) {
	return [...dom.window.document.querySelectorAll("button")].filter(
		(b) => b.textContent === text,
	);
}

test("已回覆的卡：管道、收到的時間、記下、內容與附件連結（機敏檔，新分頁開啟）", async () => {
	await openPage(
		transportWith({
			getCase: () => ({ case: kase({}) }),
			listCaseReports: () => ({ reports: [] }),
			listCaseInquiries: () => ({
				inquiries: [
					inquiry({
						state: CaseInquiryState.REPLIED,
						reply: {
							body: "已附進貨單",
							channel: CaseInquiryReplyChannel.EMAIL,
							receiveTime: ts(T0),
							recordTime: ts(T0),
							recordedByAdminId: "9002",
							evidence: [
								{
									position: 0,
									viewUri: `/api/files/admin/moderation/case_inquiries/${INQUIRY_ID}/evidence/0`,
								},
								{ position: 1, viewUri: "https://evil.example/x" },
							],
						},
					}),
				],
			}),
		}),
	);
	assert.match(bodyText(), /提供紀錄・已回覆/u);
	assert.match(bodyText(), /Email/u);
	assert.match(bodyText(), /已附進貨單/u);
	const links = [
		...dom.window.document.querySelectorAll("[data-inquiry-id] a"),
	] as HTMLAnchorElement[];
	assert.deepEqual(
		links.map((a) => [a.textContent, a.getAttribute("href"), a.rel, a.target]),
		[
			[
				"附件 1",
				`/api/bff/api/files/admin/moderation/case_inquiries/${INQUIRY_ID}/evidence/0`,
				"noopener noreferrer",
				"_blank",
			],
		],
		"不是後台檔案路徑的網址不給連結，只顯示名稱",
	);
	assert.match(bodyText(), /附件 2/u);
});

test("賣家在賣家中心的回覆：管道是賣家中心，顯示回覆的帳號，不顯示管理員記下的欄位", async () => {
	await openPage(
		transportWith({
			getCase: () => ({ case: kase({}) }),
			listCaseReports: () => ({ reports: [] }),
			listCaseInquiries: () => ({
				inquiries: [
					inquiry({
						state: CaseInquiryState.REPLIED,
						reply: {
							body: "我們已補上進貨單",
							channel: CaseInquiryReplyChannel.SELLER_CENTER,
							receiveTime: ts(T0),
							recordTime: ts(T0),
							repliedByAccountId: "3301",
							evidence: [],
						},
					}),
				],
			}),
		}),
	);
	await until(() => !bodyText().includes("名稱載入中"), "對象名稱");
	assert.match(bodyText(), /賣家中心/u);
	assert.match(bodyText(), /回覆的帳號/u);
	assert.match(bodyText(), /回覆的帳號名稱3301/u);
	assert.match(bodyText(), /我們已補上進貨單/u);
	assert.doesNotMatch(bodyText(), /記下/u);
});

test("詢問讀取失敗：只影響詢問區塊，顯示失敗句與重試；重試成功後列出", async () => {
	let calls = 0;
	await openPage(
		transportWith({
			getCase: () => ({ case: kase({}) }),
			listCaseReports: () => ({ reports: [] }),
			listCaseInquiries: () => {
				calls++;
				if (calls === 1) throw new ConnectError("x", Code.Unavailable);
				return { inquiries: [inquiry({})] };
			},
		}),
	);
	await until(() => bodyText().includes("重試"), "失敗與重試");
	assert.match(bodyText(), /檢舉案件/u, "其他區塊照常");
	await click("重試");
	await until(() => bodyText().includes("請提供進貨紀錄"), "重試後列出");
});

test("詢問賣家：說明必填；請求帶種類、去掉前後空白的說明與期限；失敗後重送沿用同一個 request_id，改內容換新的", async () => {
	const requests: Req[] = [];
	let fail = true;
	await openPage(
		transportWith({
			getCase: () => ({ case: kase({ canCreateInquiry: true }) }),
			createCaseInquiry: (req) => {
				requests.push(req);
				if (fail) throw new ConnectError("x", Code.Unavailable);
				return { inquiry: inquiry({}), case: kase({}) };
			},
		}),
	);
	await click("詢問賣家");
	await fill("create-case-inquiry-kind", String(CaseInquiryKind.RECORDS));
	await submit("記下詢問");
	assert.match(bodyText(), /請填寫給賣家的說明。/u);
	assert.equal(requests.length, 0, "沒填說明不送出");

	await fill("create-case-inquiry-message", "  請提供 10 月的進貨紀錄  ");
	await fill("create-case-inquiry-due", "2026-10-25T10:00");
	await submit("記下詢問");
	await until(() => requests.length === 1, "第一次送出");
	await until(() => !footerButton("送出中…"), "失敗後可再送");
	const first = requests[0];
	assert.equal(first.caseId, CASE_ID);
	assert.equal(first.kind, CaseInquiryKind.RECORDS);
	assert.equal(first.message, "請提供 10 月的進貨紀錄");
	assert.ok(first.dueTime, "有選期限就帶");
	assert.match(String(first.requestId), /^[0-9a-f-]{36}$/u);

	await submit("記下詢問");
	await until(() => requests.length === 2, "重送");
	assert.equal(
		requests[1].requestId,
		first.requestId,
		"同一份內容重送同一個 id",
	);

	await fill("create-case-inquiry-message", "請改提供 9 月的");
	fail = false;
	await submit("記下詢問");
	await until(() => requests.length === 3, "改內容後送出");
	assert.notEqual(requests[2].requestId, first.requestId);
	await until(
		() => maybeById("create-case-inquiry-kind") === null,
		"成功後關閉",
	);
});

test("詢問賣家：不選期限就不帶期限欄位（由伺服器取 72 小時）", async () => {
	const requests: Req[] = [];
	await openPage(
		transportWith({
			getCase: () => ({ case: kase({ canCreateInquiry: true }) }),
			createCaseInquiry: (req) => {
				requests.push(req);
				return { inquiry: inquiry({}), case: kase({}) };
			},
		}),
	);
	await click("詢問賣家");
	await fill("create-case-inquiry-kind", String(CaseInquiryKind.EXPLANATION));
	await fill("create-case-inquiry-message", "請說明");
	await submit("記下詢問");
	await until(() => requests.length === 1, "送出");
	assert.equal(requests[0].dueTime, undefined);
	assert.equal(requests[0].kind, CaseInquiryKind.EXPLANATION);
});

test("記下回覆：附件上傳成機敏檔再送出 staged token（依選檔順序）；送出失敗後再按一次不重傳", async () => {
	const requests: Req[] = [];
	const uploaded: string[] = [];
	let fail = true;
	const transport = transportWith({});
	const m = mount(
		h(ReplyDialog, {
			inquiry: inquiry({ canRecordReply: true }),
			onClose: () => {},
			upload: async (file: File) => {
				uploaded.push(file.name);
				return `token-${file.name}`;
			},
			onConfirm: async (req: Req) => {
				requests.push(req);
				if (fail) throw new ConnectError("x", Code.Unavailable);
			},
		}),
		transport,
	);
	await m.render({ settle: false });
	const time = byId<HTMLInputElement>("record-inquiry-reply-time");
	assert.equal(time.step, "1", "輸入框開放到秒");
	await fill(
		"record-inquiry-reply-channel",
		String(CaseInquiryReplyChannel.PHONE),
	);
	await fill("record-inquiry-reply-body", " 已電話回覆 ");
	const input = byId<HTMLInputElement>("record-inquiry-reply-files");
	const pdf = new dom.window.File(["%PDF-1.4"], "invoice.pdf", {
		type: "application/pdf",
	});
	const png = new dom.window.File(
		[new Uint8Array([137, 80, 78, 71])],
		"shot.png",
		{
			type: "image/png",
		},
	);
	await React.act(async () => {
		Object.defineProperty(input, "files", {
			value: [pdf, png],
			configurable: true,
		});
		input.dispatchEvent(new dom.window.Event("change", { bubbles: true }));
	});
	assert.match(bodyText(), /invoice\.pdf/u);
	assert.match(bodyText(), /shot\.png/u);
	await submit("記下回覆");
	await until(() => requests.length === 1, "第一次送出");
	assert.deepEqual(uploaded, ["invoice.pdf", "shot.png"]);
	assert.deepEqual(requests[0].evidenceTokens, [
		"token-invoice.pdf",
		"token-shot.png",
	]);
	assert.equal(requests[0].id, INQUIRY_ID);
	assert.equal(requests[0].channel, CaseInquiryReplyChannel.PHONE);
	assert.equal(requests[0].body, "已電話回覆");
	assert.ok(requests[0].receiveTime, "收到的時間預設現在");

	fail = false;
	await until(() => !footerButton("送出中…"), "失敗後可再送");
	await submit("記下回覆");
	await until(() => requests.length === 2, "重送");
	assert.deepEqual(uploaded, ["invoice.pdf", "shot.png"], "沒有重傳");
});

async function mountReplyDialog(
	props: Record<string, unknown>,
	onConfirm: (req: Req) => Promise<void> = async () => {},
) {
	const m = mount(
		h(ReplyDialog, {
			inquiry: inquiry({ canRecordReply: true }),
			onClose: () => {},
			onConfirm,
			...props,
		}),
		transportWith({}),
	);
	await m.render({ settle: false });
	return m;
}

async function pickFiles(count: number) {
	const input = byId<HTMLInputElement>("record-inquiry-reply-files");
	await React.act(async () => {
		Object.defineProperty(input, "files", {
			value: Array.from(
				{ length: count },
				(_, i) =>
					new dom.window.File(["x"], `f${i}.pdf`, { type: "application/pdf" }),
			),
			configurable: true,
		});
		input.dispatchEvent(new dom.window.Event("change", { bubbles: true }));
	});
}

test("記下回覆：上傳失敗一律顯示固定的失敗句（J15），不顯示內部錯誤字串，不送出請求", async () => {
	const requests: Req[] = [];
	await mountReplyDialog(
		{
			upload: async () => {
				throw new Error("機敏檔上傳失敗：缺少 stagedToken");
			},
		},
		async (req) => {
			requests.push(req);
		},
	);
	await pickFiles(1);
	await submit("記下回覆");
	await until(
		() => bodyText().includes("記下失敗，沒有寫入；請確認網路狀態後再試一次。"),
		"失敗句",
	);
	assert.doesNotMatch(bodyText(), /機敏檔上傳失敗|stagedToken/u);
	assert.equal(requests.length, 0);
});

test("記下回覆：onConfirm 的 Connect 錯誤仍顯示伺服器的句子", async () => {
	await mountReplyDialog({}, async () => {
		throw withMessage(Code.InvalidArgument, "回覆內容太長了。");
	});
	await submit("記下回覆");
	await until(() => bodyText().includes("回覆內容太長了。"), "伺服器句");
});

test("記下回覆：附件上限取自伺服器（reply_evidence_max）；超過在上傳之前擋下，剛好就上傳", async () => {
	const uploaded: string[] = [];
	const requests: Req[] = [];
	await mountReplyDialog(
		{
			inquiry: inquiry({ canRecordReply: true, replyEvidenceMax: 2 }),
			upload: async (file: File) => {
				uploaded.push(file.name);
				return `t-${file.name}`;
			},
		},
		async (req) => {
			requests.push(req);
		},
	);
	assert.match(bodyText(), /附件（選填，最多 2 份）/u);
	await pickFiles(3);
	await submit("記下回覆");
	await until(
		() => bodyText().includes("附件最多 2 份，請移除多的檔案。"),
		"超過上限",
	);
	assert.deepEqual(uploaded, [], "沒有上傳");
	assert.equal(requests.length, 0);

	await pickFiles(2);
	assert.doesNotMatch(bodyText(), /請移除多的檔案/u, "改選之後清掉提示");
	await submit("記下回覆");
	await until(() => requests.length === 1, "送出");
	assert.deepEqual(uploaded, ["f0.pdf", "f1.pdf"]);
});

test("記下回覆與撤回：已記過／已撤回時顯示橫幅（這次沒有寫入）", async () => {
	await openPage(
		transportWith({
			getCase: () => ({ case: kase({}) }),
			listCaseReports: () => ({ reports: [] }),
			listCaseInquiries: () => ({
				inquiries: [inquiry({ canRecordReply: true, canWithdraw: true })],
			}),
			recordCaseInquiryReply: () => ({
				inquiry: inquiry({ state: CaseInquiryState.REPLIED }),
				case: kase({}),
				alreadyRecorded: true,
			}),
			withdrawCaseInquiry: () => ({
				inquiry: inquiry({ state: CaseInquiryState.WITHDRAWN }),
				case: kase({}),
				alreadyWithdrawn: true,
			}),
		}),
	);
	await click("記下回覆");
	await fill(
		"record-inquiry-reply-channel",
		String(CaseInquiryReplyChannel.OTHER),
	);
	await fill("record-inquiry-reply-body", "電話裡說的");
	await submit("記下回覆");
	await until(
		() => bodyText().includes("這筆詢問先前已記下回覆，這次沒有再記一筆。"),
		"已記過橫幅",
	);
	await click("撤回");
	assert.match(bodyText(), /撤回詢問/u);
	assert.match(bodyText(), /撤回之後賣家不必再回覆。/u);
	assert.doesNotMatch(bodyText(), /賣家端的畫面上線前/u);
	await submit("撤回");
	await until(() => bodyText().includes("這筆詢問先前已撤回。"), "已撤回橫幅");
});

test("撤回詢問：請求只帶詢問 id；伺服器的失敗句顯示在對話框裡", async () => {
	const requests: Req[] = [];
	await openPage(
		transportWith({
			getCase: () => ({ case: kase({}) }),
			listCaseReports: () => ({ reports: [] }),
			listCaseInquiries: () => ({
				inquiries: [inquiry({ canWithdraw: true })],
			}),
			withdrawCaseInquiry: (req) => {
				requests.push(req);
				throw withMessage(Code.FailedPrecondition, "這筆詢問已回覆。");
			},
		}),
	);
	await click("撤回");
	await submit("撤回");
	await until(() => bodyText().includes("這筆詢問已回覆。"), "失敗句");
	assert.deepEqual(requests.map(plain), [{ id: INQUIRY_ID }]);
});

test("等賣家：頁首狀態旁有「等賣家」標記；決定對話框加提示（不擋送出）", async () => {
	await openPage(
		transportWith({
			getCase: () => ({
				case: kase({ awaitingSeller: true, canDecide: true }),
			}),
		}),
	);
	assert.match(
		dom.window.document.querySelector(".header-title-row")?.textContent ?? "",
		/進行中.*等賣家/u,
	);
	await click("決定");
	await until(
		() => bodyText().includes("還有一筆詢問在等賣家回覆；結案會撤回它。"),
		"結案提示",
	);
	assert.ok(footerButton("確認決定")?.hasAttribute("disabled") === false);

	await openPage(transportWith({ getCase: () => ({ case: kase({}) }) }));
	assert.doesNotMatch(
		dom.window.document.querySelector(".header-title-row")?.textContent ?? "",
		/等賣家/u,
	);
});

const WARNING =
	"這是聊天訊息的檢舉。向賣家發詢問後，賣家可能因此知道是誰檢舉了他。";

test("詢問賣家：伺服器給了 inquiry_warning 就在對話框顯示；沒給就沒有提醒", async () => {
	await openPage(
		transportWith({
			getCase: () => ({
				case: kase({ canCreateInquiry: true, inquiryWarning: WARNING }),
			}),
		}),
	);
	assert.doesNotMatch(bodyText(), /賣家可能因此知道是誰檢舉了他/u);
	await click("詢問賣家");
	assert.ok(
		dom.window.document
			.querySelector('[role="dialog"]')
			?.textContent?.includes(WARNING),
	);

	await openPage(
		transportWith({
			getCase: () => ({ case: kase({ canCreateInquiry: true }) }),
		}),
	);
	await click("詢問賣家");
	assert.doesNotMatch(bodyText(), /賣家可能因此知道是誰檢舉了他/u);
});
