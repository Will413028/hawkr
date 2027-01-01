import assert from "node:assert/strict";
import test from "node:test";
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { createRouterTransport, type Transport } from "@connectrpc/connect";
import { IdentityAdminService } from "@hawkr/api/gen/hawkr/admin/identity/v1alpha1/identity_pb";
import { MeasureKind } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import {
	CaseDecision,
	CaseMeasureRelation,
	type CaseMeasureSchema,
	CaseSchema,
	CaseState,
	ModerationAdminService,
	ReportedContentSnapshotSchema,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { SellerAdminService } from "@hawkr/api/gen/hawkr/admin/seller/v1alpha1/seller_pb";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import { MeasureState } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import {
	bodyText,
	buttonByText,
	dom,
	mount,
	navigation,
	React,
	requireFromTest,
	until,
} from "./fixtures/dom-harness";
import {
	accountReferencesById,
	adminsById,
	storesById,
} from "./fixtures/reference-handlers";

const { ToastProvider } = requireFromTest("../src/components/UI/Toast") as {
	ToastProvider: unknown;
};
const Page = requireFromTest("../src/app/admin/moderation/cases/[id]/page")
	.default as unknown;
const h = React.createElement;
const T0 = Date.UTC(2026, 10, 1);

function closedHide(patch: MessageInitShape<typeof CaseSchema> = {}) {
	return create(CaseSchema, {
		id: "case-1",
		target: { kind: SubjectKind.REVIEW, id: "rv-1" },
		state: CaseState.CLOSED,
		decision: CaseDecision.VIOLATION,
		createTime: timestampFromMs(T0),
		etag: "e1",
		...patch,
	} as MessageInitShape<typeof CaseSchema>);
}

function setup(
	current: () => ReturnType<typeof closedHide>,
	snapshot?: MessageInitShape<typeof ReportedContentSnapshotSchema>,
	measures: MessageInitShape<typeof CaseMeasureSchema>[] = [],
) {
	const transport: Transport = createRouterTransport(({ service }) => {
		service(IdentityAdminService, {
			batchGetAccountReferences: accountReferencesById,
			batchGetAdmins: adminsById,
		} as never);
		service(SellerAdminService, { batchGetStores: storesById } as never);
		service(ModerationAdminService, {
			listCaseNotes: () => ({ notes: [] }),
			listCaseReports: () => ({ reports: [] }),
			listCaseInquiries: () => ({ inquiries: [] }),
			getCase: () => ({
				case: current(),
				measures,
				snapshots: snapshot
					? [create(ReportedContentSnapshotSchema, snapshot)]
					: [],
			}),
		} as never);
	});
	return { transport };
}

async function open(transport: Transport) {
	navigation.params = { id: "case-1" };
	const m = mount(h(ToastProvider, null, h(Page)), transport);
	await m.render();
	return m;
}

test("快照：評價顯示評分、內文與店家回覆", async () => {
	const { transport } = setup(() => closedHide(), {
		content: {
			case: "review",
			value: {
				authorId: "b-9",
				storeId: "s-3",
				rating: 2,
				body: "很差的評價內文",
				replyBody: "店家的回覆內文",
			},
		},
	});
	await open(transport);
	await until(() => bodyText().includes("名稱b-9"), "作者名稱");
	const text = bodyText();
	assert.ok(text.includes("被檢舉內容"));
	assert.ok(text.includes("很差的評價內文"));
	assert.ok(text.includes("店家的回覆內文"));
	assert.ok(text.includes("名稱b-9"));
});

const otherKinds = [
	[
		"評價回覆",
		{
			case: "reviewReply",
			value: {
				storeId: "s-1",
				reviewId: "rv-8",
				body: "回覆內文",
			},
		},
		"回覆內文",
	],
	["買家", { case: "buyer", value: { displayName: "小明" } }, "小明"],
	[
		"社群",
		{
			case: "social",
			value: { authorKind: "STORE", authorId: "5", body: "貼文內文" },
		},
		"貼文內文",
	],
] as const;

for (const [name, content, expected] of otherKinds) {
	test(`快照：${name}顯示自己的欄位`, async () => {
		const { transport } = setup(() => closedHide(), {
			content: content as never,
		});
		await open(transport);
		assert.ok(bodyText().includes(expected), expected);
	});
}

test("快照：聊天前後文依序顯示，已隱藏與已抹除是墓碑、不顯示內文", async () => {
	const { transport } = setup(
		() =>
			closedHide({
				target: { kind: SubjectKind.CHAT_MESSAGE, id: "m-1" },
			}),
		{
			content: {
				case: "chat",
				value: {
					authorKind: "BUYER",
					authorId: "b-1",
					body: "被檢舉的訊息",
					conversationId: "conv-1",
					seq: BigInt(5),
					context: [
						{
							seq: BigInt(4),
							senderKind: "STORE",
							senderId: "7",
							body: "正常前文",
						},
						{
							seq: BigInt(6),
							senderKind: "BUYER",
							senderId: "b-1",
							body: "祕密內文",
							hidden: true,
						},
						{
							seq: BigInt(7),
							senderKind: "BUYER",
							senderId: "b-1",
							body: "抹除內文",
							erased: true,
						},
					],
				},
			},
		},
	);
	await open(transport);
	const text = bodyText();
	assert.ok(text.includes("正常前文"));
	assert.ok(text.includes("（此訊息已被隱藏）"));
	assert.ok(text.includes("（此訊息已被移除）"));
	assert.ok(!text.includes("（已隱藏）"));
	assert.ok(!text.includes("祕密內文"));
	assert.ok(!text.includes("抹除內文"));
	assert.ok(text.indexOf("#4") < text.indexOf("#6"));
});

test("快照：聊天被檢舉的那一則依 seq 排進前後文並標記，每行有發送時間", async () => {
	const { transport } = setup(
		() =>
			closedHide({
				target: { kind: SubjectKind.CHAT_MESSAGE, id: "m-1" },
			}),
		{
			content: {
				case: "chat",
				value: {
					authorKind: "BUYER",
					authorId: "b-1",
					body: "被檢舉的訊息",
					conversationId: "conv-1",
					seq: BigInt(5),
					authoredTime: timestampFromMs(Date.UTC(2026, 10, 1, 4, 5)),
					context: [
						{
							seq: BigInt(4),
							senderKind: "STORE",
							senderId: "7",
							body: "前文",
							sendTime: timestampFromMs(Date.UTC(2026, 10, 1, 4, 3)),
						},
						{
							seq: BigInt(6),
							senderKind: "STORE",
							senderId: "7",
							body: "後文",
							sendTime: timestampFromMs(Date.UTC(2026, 10, 1, 4, 7)),
						},
					],
				},
			},
		},
	);
	await open(transport);
	const items = [...dom.window.document.querySelectorAll("li[data-reported]")];
	assert.equal(items.length, 3);
	assert.deepEqual(
		items.map((li) => li.getAttribute("data-reported")),
		["false", "true", "false"],
	);
	assert.ok(items[0]?.textContent?.includes("#4・2026/11/01 12:03"));
	assert.ok(items[1]?.textContent?.includes("#5・2026/11/01 12:05・被檢舉"));
	assert.ok(items[1]?.textContent?.includes("被檢舉的訊息"));
	assert.ok(items[2]?.textContent?.includes("#6・2026/11/01 12:07"));
});

test("沒有快照：顯示已清除的說明", async () => {
	const { transport } = setup(() => closedHide());
	await open(transport);
	assert.ok(bodyText().includes("沒有內容快照"));
});

test("買家內容下架：處分清單寫隱藏內容並連到措施，案件頁沒有撤銷與裁定", async () => {
	await open(
		setup(() => closedHide(), undefined, [
			{
				measureId: "m-9",
				relation: CaseMeasureRelation.CREATED,
				kind: MeasureKind.CONTENT_TAKEDOWN,
				state: MeasureState.ISSUED,
				subject: { case: "buyerId", value: "b-9" },
			},
		]).transport,
	);
	const text = bodyText();
	assert.ok(text.includes("隱藏內容"));
	assert.ok(!text.includes("下架內容"));
	assert.ok(
		dom.window.document.querySelector('a[href="/admin/measures/m-9"]') !== null,
	);
	assert.ok(buttonByText("撤銷隱藏") === undefined);
	assert.ok(buttonByText("裁定申覆") === undefined);
});
