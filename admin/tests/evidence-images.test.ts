import assert from "node:assert/strict";
import test from "node:test";
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import { MeasureSchema } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import {
	ModerationAdminService,
	ReportedContentSnapshotSchema,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import { ContentSnapshotState } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";

import {
	bodyText,
	click,
	dom,
	mount,
	navigation,
	React,
	requireFromTest,
	until,
} from "./fixtures/dom-harness";

const h = React.createElement as (...args: unknown[]) => unknown;
const { EvidenceImages } = requireFromTest(
	"../src/app/admin/governance/EvidenceImages",
) as { EvidenceImages: unknown };
const { CaseSnapshotsSection } = requireFromTest(
	"../src/app/admin/moderation/cases/[id]/CaseSnapshots",
) as { CaseSnapshotsSection: unknown };
const { MeasureContentSection } = requireFromTest(
	"../src/app/admin/measures/[id]/MeasureSections",
) as { MeasureContentSection: unknown };
const Page = requireFromTest("../src/app/admin/match-reviews/[id]/page")
	.default as unknown;
const { ToastProvider } = requireFromTest("../src/components/UI/Toast") as {
	ToastProvider: unknown;
};

const uri = (asset: string) =>
	`/api/files/admin/moderation/evidence_snapshots/snap/images/${asset}`;
const image = (asset: string, alt = "") => ({
	originalAssetId: `original-${asset}`,
	secureAssetId: asset,
	alt,
	viewUri: uri(asset),
});

let current: { unmount: () => Promise<void> } | undefined;

async function show(
	element: unknown,
	transport = createRouterTransport(() => {}),
) {
	await current?.unmount();
	const mounted = mount(element, transport);
	current = mounted;
	await mounted.render({ settle: false });
}

const all = <T extends Element>(selector: string) => [
	...dom.window.document.querySelectorAll<T>(selector),
];
const sources = () => all("img").map((img) => img.getAttribute("src"));
const bff = (...assets: string[]) => assets.map((a) => `/api/bff${uri(a)}`);

function assertNoImageIds() {
	assert.doesNotMatch(bodyText(), /asset-|original-/u);
}

test("案件頁：每一種快照的圖片都是縮圖，畫面上沒有圖片 ID", async () => {
	const snapshot = (
		id: string,
		content: MessageInitShape<typeof ReportedContentSnapshotSchema>["content"],
	) => create(ReportedContentSnapshotSchema, { id, content });
	await show(
		h(CaseSnapshotsSection, {
			snapshots: [
				snapshot("s1", {
					case: "product",
					value: {
						snapshot: {
							title: "蜂蜜",
							description: [
								{ block: { case: "paragraph", value: "圖前段落" } },
								{
									block: {
										case: "image",
										value: { originalAssetId: "original-asset-inline" },
									},
								},
								{ block: { case: "paragraph", value: "圖後段落" } },
							],
						},
						gallery: [image("asset-gallery", "正面")],
						descriptionImages: [image("asset-inline")],
					},
				}),
				snapshot("s2", {
					case: "social",
					value: { body: "貼文", images: [image("asset-social")] },
				}),
				snapshot("s3", {
					case: "review",
					value: { body: "評價", images: [image("asset-review")] },
				}),
				snapshot("s4", {
					case: "chat",
					value: {
						seq: BigInt(2),
						body: "本則",
						images: [image("asset-chat")],
						context: [{ seq: BigInt(1), images: [image("asset-context")] }],
					},
				}),
				snapshot("s5", {
					case: "buyer",
					value: { displayName: "小明", avatar: image("asset-avatar") },
				}),
				snapshot("s6", {
					case: "store",
					value: { logo: image("asset-logo"), cover: image("asset-cover") },
				}),
			],
		}),
	);
	assert.deepEqual(
		sources(),
		bff(
			"asset-gallery",
			"asset-inline",
			"asset-social",
			"asset-review",
			"asset-chat",
			"asset-context",
			"asset-chat",
			"asset-avatar",
			"asset-logo",
			"asset-cover",
		),
	);
	assertNoImageIds();
	const first = all<HTMLImageElement>("img")[0];
	assert.equal(first?.alt, "證據圖片 1：正面");
	assert.equal(first?.getAttribute("loading"), "lazy");
	const link = first?.closest("a");
	assert.equal(link?.getAttribute("href"), bff("asset-gallery")[0]);
	assert.equal(link?.getAttribute("target"), "_blank");
	const html = dom.window.document.body.innerHTML;
	assert.ok(html.indexOf("圖前段落") < html.indexOf("asset-inline"));
	assert.ok(html.indexOf("asset-inline") < html.indexOf("圖後段落"));
});

test("措施頁：每個下架對象顯示自己的圖片；沒有圖片與快照已清除各有文字", async () => {
	await show(
		h(MeasureContentSection, {
			measure: create(MeasureSchema, {
				id: "m1",
				contents: [
					{
						kind: SubjectKind.PRODUCT,
						id: "p1",
						snapshotState: ContentSnapshotState.CAPTURED,
					},
					{
						kind: SubjectKind.POST,
						id: "t1",
						snapshotState: ContentSnapshotState.CAPTURED,
					},
					{
						kind: SubjectKind.POST,
						id: "t2",
						snapshotState: ContentSnapshotState.CLEARED,
					},
				],
				contentBodies: [
					{
						kind: SubjectKind.PRODUCT,
						id: "p1",
						images: [image("asset-product")],
					},
					{ kind: SubjectKind.POST, id: "t1" },
				],
			}),
		}),
	);
	assert.deepEqual(sources(), bff("asset-product"));
	assert.match(bodyText(), /沒有圖片/u);
	assert.match(bodyText(), /快照已清除/u);
	assertNoImageIds();
});

test("待審頁：兩邊的圖片並列；沒有快照與沒有圖片各有文字", async () => {
	const open = async (review: Record<string, unknown>) => {
		navigation.params = { id: "mr1" };
		await show(
			h(ToastProvider, null, h(Page)),
			createRouterTransport(({ service }) => {
				service(ModerationAdminService, {
					getMatchReview: () => ({ review: { id: "mr1", ...review } }),
				} as never);
			}),
		);
		await until(() => bodyText().includes("快照圖片"), "快照圖片區塊");
	};
	await open({
		contentSnapshot: { snapshotId: "s1", images: [image("asset-content")] },
		entrySnapshot: { snapshotId: "s2", images: [image("asset-entry")] },
	});
	assert.deepEqual(sources(), bff("asset-content", "asset-entry"));
	assert.match(bodyText(), /這件內容[\s\S]*命中樣本所在的內容/u);
	assertNoImageIds();
	await open({ contentSnapshot: { snapshotId: "s1" } });
	assert.deepEqual(sources(), []);
	assert.match(bodyText(), /沒有圖片/u);
	assert.match(bodyText(), /快照已清除/u);
});

test("view_uri 不在後台檔案路徑底下時不發請求", async () => {
	await show(
		h(EvidenceImages, {
			images: [
				"https://example.com/x.png",
				"/api/files/admin/../x",
				"//example.com/x",
				"",
			].map((viewUri) => ({ ...image("asset-bad"), viewUri })),
		}),
	);
	assert.deepEqual(sources(), []);
	assert.equal(all("a").length, 0);
	assert.match(bodyText(), /無法讀取/u);
});

test("圖片讀取失敗：顯示原因與重試，不留破圖；重試後重新載入", async () => {
	await show(h(EvidenceImages, { images: [image("asset-pending")] }));
	await React.act(async () => {
		all("img")[0]?.dispatchEvent(new dom.window.Event("error"));
	});
	assert.deepEqual(sources(), []);
	assert.match(bodyText(), /圖片讀取失敗，剛送出的內容可能還在處理/u);
	await click("重試");
	assert.deepEqual(sources(), bff("asset-pending"));
});
