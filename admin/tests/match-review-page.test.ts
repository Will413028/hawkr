import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import {
	Code,
	ConnectError,
	createRouterTransport,
	type Transport,
} from "@connectrpc/connect";
import {
	BadRequestSchema,
	ErrorInfoSchema,
} from "@hawkr/api/gen/google/rpc/error_details_pb";
import {
	LiftReason,
	MatchReviewDecision,
	MatchReviewStatus,
} from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { ReviewQueueAdminService } from "@hawkr/api/gen/hawkr/admin/reviewqueue/v1alpha1/review_queue_pb";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";

import {
	bodyText,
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
import { versionConflict } from "./fixtures/report-fixtures";

const Page = requireFromTest("../src/app/admin/match-reviews/[id]/page")
	.default as unknown;
const { ToastProvider } = requireFromTest("../src/components/UI/Toast") as {
	ToastProvider: unknown;
};
const h = React.createElement as (...args: unknown[]) => unknown;

type Req = Record<string, unknown>;

const OPEN = {
	id: "mr1",
	etag: "1",
	status: MatchReviewStatus.OPEN,
	storeId: "s1",
	storeName: "小農",
	contentKind: SubjectKind.PRODUCT,
	contentId: "p1",
	canResolve: true,
};

function transportWith(opts: {
	reviews: Req[];
	resolve: (req: Req) => unknown;
}): Transport {
	let reads = 0;
	return createRouterTransport(({ service }) => {
		service(ModerationAdminService, {
			getMatchReview: () => ({
				review: opts.reviews[Math.min(reads++, opts.reviews.length - 1)],
			}),
			resolveMatchReview: (req: Req) => opts.resolve(req),
		} as never);
		service(ReviewQueueAdminService, {
			listReviewQueue: () => ({ items: [] }),
		} as never);
	});
}

function dialogButton(text: string): Element {
	const button = [
		...dom.window.document.querySelectorAll("[role=dialog] button"),
	].find((b) => b.textContent === text);
	assert.ok(button, `對話框裡找不到「${text}」`);
	return button;
}

function radio(label: string): Element {
	const input = [...dom.window.document.querySelectorAll("[role=dialog] label")]
		.find((l) => l.textContent === label)
		?.querySelector("input");
	assert.ok(input, `對話框裡找不到「${label}」`);
	return input;
}

let current: { unmount: () => Promise<void> } | undefined;

async function openPage(transport: Transport) {
	await current?.unmount();
	navigation.params = { id: "mr1" };
	const m = mount(h(ToastProvider, null, h(Page)), transport);
	current = m;
	await m.render();
	return m;
}

async function typeNote(text: string) {
	await React.act(async () => {
		setValue(byId("match-review-note"), text);
	});
}

test("放行：送出 RELEASE 與註記，成功後關閉對話框並提示", async () => {
	const sent: Req[] = [];
	const m = await openPage(
		transportWith({
			reviews: [OPEN, { ...OPEN, status: MatchReviewStatus.RELEASED }],
			resolve: (req) => {
				sent.push(req);
				return { review: { ...OPEN, status: MatchReviewStatus.RELEASED } };
			},
		}),
	);
	m.queryClient.setQueryData(["products", "detail", "p1"], { id: "p1" });
	await click("放行");
	await typeNote("不同商品");
	await clickElement(radio("這件沒有違規"));
	await click("確認放行");
	await until(() => bodyText().includes("已送出判定"), "成功提示");
	assert.equal(sent.length, 1);
	assert.equal(sent[0]?.decision, MatchReviewDecision.RELEASE);
	assert.equal(sent[0]?.note, "不同商品");
	assert.equal(maybeById("match-review-note"), null, "對話框已關閉");
	assert.equal(
		m.queryClient.getQueryState(["products", "detail", "p1"])?.isInvalidated,
		true,
		"商品詳情要重讀",
	);
});

test("版本衝突而重讀後仍可判定：對話框留著、保留輸入並顯示衝突句", async () => {
	await openPage(
		transportWith({
			reviews: [OPEN, { ...OPEN, etag: "2" }],
			resolve: () => {
				throw versionConflict();
			},
		}),
	);
	await click("確認重刊");
	await typeNote("圖片一致");
	await clickElement(dialogButton("確認重刊"));
	await until(
		() => bodyText().includes("這筆待審剛被其他人更新"),
		"待審的衝突句",
	);
	const note = maybeById("match-review-note") as HTMLTextAreaElement | null;
	assert.ok(note, "對話框留在原地");
	assert.equal(note.value, "圖片一致");
});

test("版本衝突而重讀後已結案：關閉對話框並提示衝突句", async () => {
	await openPage(
		transportWith({
			reviews: [
				OPEN,
				{
					...OPEN,
					etag: "2",
					status: MatchReviewStatus.VOIDED,
					canResolve: false,
				},
			],
			resolve: () => {
				throw versionConflict();
			},
		}),
	);
	await click("放行");
	await clickElement(radio("這件沒有違規"));
	await click("確認放行");
	await until(
		() => bodyText().includes("這筆待審剛被其他人更新"),
		"待審的衝突句",
	);
	assert.equal(maybeById("match-review-note"), null, "對話框已關閉");
	assert.ok(bodyText().includes("已失效"));
});

const EVIDENCE = {
	...OPEN,
	contentSnapshot: {
		snapshotId: "snap-1",
		images: [
			{
				originalAssetId: "asset-1",
				viewUri: "/api/files/admin/catalog/snapshots/snap-1/images/asset-1",
				repostDetectable: true,
			},
		],
	},
};

function contentBox(): HTMLInputElement {
	const found = dom.window.document.querySelector(
		'[role=dialog] input[aria-label="違規圖片 1"]',
	);
	assert.ok(found, "對話框裡沒有違規圖片勾選框");
	return found as HTMLInputElement;
}

test("確認重刊沒選違規圖片不送出，選了帶快照版本與選擇", async () => {
	const sent: Req[] = [];
	await openPage(
		transportWith({
			reviews: [EVIDENCE],
			resolve: (req) => {
				sent.push(req);
				return { review: { ...OPEN, status: MatchReviewStatus.CONFIRMED } };
			},
		}),
	);
	await click("確認重刊");
	await clickElement(dialogButton("確認重刊"));
	assert.equal(sent.length, 0);
	assert.ok(bodyText().includes("請選擇違規圖片，或勾選「沒有違規圖片」。"));
	await clickElement(contentBox());
	await clickElement(dialogButton("確認重刊"));
	await until(() => sent.length === 1, "ResolveMatchReview 的請求");
	assert.equal(sent[0]?.snapshotId, "snap-1");
	const selection = sent[0]?.violatingImages as {
		choice: { case: string; value: { originalAssetIds: string[] } };
	};
	assert.equal(selection.choice.case, "images");
	assert.deepEqual(selection.choice.value.originalAssetIds, ["asset-1"]);
});

test("放行不顯示違規圖片，也不送版本與選擇", async () => {
	const sent: Req[] = [];
	await openPage(
		transportWith({
			reviews: [EVIDENCE],
			resolve: (req) => {
				sent.push(req);
				return { review: { ...OPEN, status: MatchReviewStatus.RELEASED } };
			},
		}),
	);
	await click("放行");
	assert.ok(!bodyText().includes("沒有違規圖片"));
	await clickElement(radio("這件沒有違規"));
	await clickElement(dialogButton("確認放行"));
	await until(() => sent.length === 1, "ResolveMatchReview 的請求");
	assert.equal(sent[0]?.violatingImages, undefined);
	assert.equal(sent[0]?.snapshotId, "");
});

test("確認時內容的圖片已經不同：重讀待審、清空選擇並提示", async () => {
	const sent: Req[] = [];
	await openPage(
		transportWith({
			reviews: [EVIDENCE, EVIDENCE],
			resolve: (req) => {
				sent.push(req);
				throw new ConnectError("images", Code.InvalidArgument, undefined, [
					{
						desc: BadRequestSchema,
						value: create(BadRequestSchema, {
							fieldViolations: [{ field: "violating_images" }],
						}),
					},
				]);
			},
		}),
	);
	await click("確認重刊");
	await clickElement(contentBox());
	await clickElement(dialogButton("確認重刊"));
	await until(
		() => bodyText().includes("內容已變更，請重新載入後再處理。"),
		"內容變更提示",
	);
	assert.equal(sent.length, 1);
	assert.equal(contentBox().checked, false);
});

const SAMPLE = (id: string) => ({ id, storeName: "小農" });

function liftTransport(opts: {
	lists: string[][];
	resolve: (req: Req) => unknown;
}): Transport {
	let reads = 0;
	return createRouterTransport(({ service }) => {
		service(ModerationAdminService, {
			getMatchReview: () => ({ review: OPEN }),
			listSameImageSamples: () => ({
				samples:
					opts.lists[Math.min(reads++, opts.lists.length - 1)].map(SAMPLE),
			}),
			resolveMatchReview: (req: Req) => opts.resolve(req),
		} as never);
	});
}

const confirmButton = () => dialogButton("確認放行") as HTMLButtonElement;
const sameImageBox = () =>
	radio("我確認以上都是同一張沒有問題的圖") as HTMLInputElement;

test("放行：沒選解除原因不能送出；樣本錯了要勾選確認，送出看到的樣本 ID", async () => {
	const sent: Req[] = [];
	await openPage(
		liftTransport({
			lists: [["a", "b"]],
			resolve: (req) => {
				sent.push(req);
				return { review: { ...OPEN, status: MatchReviewStatus.RELEASED } };
			},
		}),
	);
	await click("放行");
	assert.equal(confirmButton().disabled, true, "沒選原因");
	await clickElement(radio("樣本錯了"));
	await until(() => bodyText().includes("我確認以上都是"), "樣本清單");
	assert.equal(confirmButton().disabled, true, "沒勾確認");
	await clickElement(sameImageBox());
	await clickElement(confirmButton());
	await until(() => sent.length === 1, "ResolveMatchReview 的請求");
	const correction = sent[0]?.correction as {
		reason: LiftReason;
		seenSampleIds: string[];
	};
	assert.equal(correction.reason, LiftReason.WRONG_SAMPLE);
	assert.deepEqual(correction.seenSampleIds, ["a", "b"]);
});

test("放行：樣本清單衝突後顯示提示、重讀清單並取消勾選", async () => {
	await openPage(
		liftTransport({
			lists: [["a"], ["a", "b"]],
			resolve: () => {
				throw new ConnectError("raw", Code.Aborted, undefined, [
					{
						desc: ErrorInfoSchema,
						value: {
							reason: "VERSION_CONFLICT",
							domain: "hawkr",
							metadata: {},
						},
					},
					{
						desc: BadRequestSchema,
						value: {
							fieldViolations: [{ field: "correction.seen_sample_ids" }],
						},
					},
				]);
			},
		}),
	);
	await click("放行");
	await clickElement(radio("樣本錯了"));
	await until(() => bodyText().includes("我確認以上都是"), "樣本清單");
	await clickElement(sameImageBox());
	await clickElement(confirmButton());
	await until(
		() => bodyText().includes("樣本清單已變更，請重新確認。"),
		"衝突提示",
	);
	await until(() => bodyText().includes("要停用的樣本 2"), "清單重讀");
	assert.equal(sameImageBox().checked, false);
	assert.equal(confirmButton().disabled, true);
});

test("放行：讀不到圖片的樣本仍列出並標示圖片無法取得", async () => {
	await openPage(liftTransport({ lists: [["s1"]], resolve: () => ({}) }));
	await click("放行");
	await clickElement(radio("樣本錯了"));
	await until(
		() => bodyText().includes("要停用的樣本 1：圖片已無法取得"),
		"無法取得的樣本",
	);
	assert.ok(sameImageBox());
});

test("沒有處分的待審判樣本錯了之後，頁面列出紀錄並可重新啟用", async () => {
	const sent: Req[] = [];
	await openPage(
		createRouterTransport(({ service }) => {
			service(ModerationAdminService, {
				getMatchReview: () => ({
					review: { ...OPEN, status: MatchReviewStatus.RELEASED },
					sampleCorrections: [
						{ id: "c1", canReactivate: true, reactivatableSampleCount: 1 },
					],
				}),
				reactivateSamples: (req: Req) => {
					sent.push(req);
					return {};
				},
			} as never);
		}),
	);
	await click("重新啟用樣本");
	await until(() => sent.length === 1, "ReactivateSamples 的請求");
	assert.equal(sent[0]?.correctionId, "c1");
});

test("放行：樣本已不存在時說明只會記住，不要求勾選", async () => {
	const sent: Req[] = [];
	await openPage(
		liftTransport({
			lists: [[]],
			resolve: (req) => {
				sent.push(req);
				return { review: { ...OPEN, status: MatchReviewStatus.RELEASED } };
			},
		}),
	);
	await click("放行");
	await clickElement(radio("樣本錯了"));
	await until(
		() => bodyText().includes("樣本已不存在，只會記住這張圖沒有問題。"),
		"空清單說明",
	);
	await clickElement(confirmButton());
	await until(() => sent.length === 1, "ResolveMatchReview 的請求");
});
