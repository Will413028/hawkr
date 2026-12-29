import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import {
	BadRequestSchema,
	ErrorInfoSchema,
} from "@hawkr/api/gen/google/rpc/error_details_pb";
import type { CreateMeasureRequest } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { ModerationAdminService } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/moderation_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import { ViolationSeverity } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import {
	bodyText,
	byId,
	click,
	clickElement,
	dom,
	mount,
	React,
	requireFromTest,
	setValue,
	until,
} from "./fixtures/dom-harness";

const ProductTakedownDialog = requireFromTest(
	"../src/app/admin/products/ProductTakedownDialog",
).default as unknown;
const h = React.createElement;

const IMAGES = [
	{
		originalAssetId: "asset-1",
		image: { uriTemplate: "https://media.test/{preset}/1.jpg" },
		alt: "正面",
		repostDetectable: true,
	},
	{
		originalAssetId: "asset-2",
		image: { uriTemplate: "https://media.test/{preset}/2.jpg" },
		alt: "",
		repostDetectable: false,
	},
];

function contentChanged() {
	return new ConnectError("changed", Code.Aborted, undefined, [
		{
			desc: ErrorInfoSchema,
			value: create(ErrorInfoSchema, {
				reason: "VERSION_CONFLICT",
				domain: "hawkr.app",
			}),
		},
		{
			desc: BadRequestSchema,
			value: create(BadRequestSchema, {
				fieldViolations: [
					{ field: "content_takedown.contents[0].content_identity" },
				],
			}),
		},
	]);
}

async function openDialog(
	images: typeof IMAGES | [] = [],
	reject: ConnectError[] = [],
) {
	const requests: CreateMeasureRequest[] = [];
	let reads = 0;
	const transport = createRouterTransport(({ service }) => {
		service(ModerationAdminService, {
			getTakedownImages: () => ({
				contentIdentity: `v${++reads}`,
				images,
			}),
		} as never);
	});
	const m = mount(
		h(ProductTakedownDialog as never, {
			product: { id: "product-1", name: "蜂蜜", storeId: "store-1" },
			onClose: () => {},
			onConfirm: async (value: CreateMeasureRequest) => {
				requests.push(value);
				const failure = reject.shift();
				if (failure) throw failure;
			},
		}),
		transport,
	);
	await m.render();
	await until(() => reads > 0, "讀取內容圖片");
	await React.act(async () => {
		setValue(byId("takedown-category"), String(PolicyCategory.MISLEADING_INFO));
		setValue(byId("takedown-severity"), String(ViolationSeverity.HIGH));
		setValue(byId("takedown-statement"), "食品安全疑慮");
		setValue(byId("takedown-note"), "已檢視商品資料");
	});
	return { requests, reads: () => reads, queryClient: m.queryClient };
}

const checkbox = (label: string) => {
	const found = [
		...dom.window.document.querySelectorAll("input[type=checkbox]"),
	].find(
		(input) =>
			input.getAttribute("aria-label") === label ||
			input.parentElement?.textContent === label,
	);
	assert.ok(found, `找不到勾選框「${label}」`);
	return found as HTMLInputElement;
};

const takedownContent = (request: CreateMeasureRequest | undefined) =>
	request?.measure.case === "contentTakedown"
		? request.measure.value.contents[0]
		: undefined;

test("商品下架送出 CONTENT_TAKEDOWN，對象、類別與理由使用表單值", async () => {
	const { requests } = await openDialog();
	await click("確認下架");
	await until(() => requests.length === 1, "CreateMeasure 的商品請求");
	const request = requests[0];
	assert.equal(request?.subject?.value, "store-1");
	assert.equal(request?.statement, "食品安全疑慮");
	assert.equal(request?.note, "已檢視商品資料");
	assert.equal(request?.measure.case, "contentTakedown");
	if (request?.measure.case !== "contentTakedown") return;
	const content = takedownContent(request);
	assert.equal(content?.content?.kind, SubjectKind.PRODUCT);
	assert.equal(content?.content?.id, "product-1");
	assert.equal(content?.contentIdentity, "v1");
	assert.equal(content?.violatingImages, undefined);
	assert.equal(
		request.measure.value.violation?.finding?.category,
		PolicyCategory.MISLEADING_INFO,
	);
	assert.equal(
		request.measure.value.violation?.finding?.severity,
		ViolationSeverity.HIGH,
	);
	assert.ok(request.requestId.length > 0);
});

test("有圖片的商品沒選違規圖片不送出，選了只送選到的", async () => {
	const { requests } = await openDialog(IMAGES);
	assert.ok(bodyText().includes("選定的圖片會用來偵測之後的重貼"));
	assert.ok(bodyText().includes("無法偵測重貼"));
	assert.equal(checkbox("違規圖片 1：正面").checked, false);
	assert.equal(checkbox("沒有違規圖片").checked, false);
	await click("確認下架");
	assert.equal(requests.length, 0);
	assert.ok(bodyText().includes("請選擇違規圖片，或勾選「沒有違規圖片」。"));
	await clickElement(checkbox("違規圖片 2"));
	await click("確認下架");
	await until(() => requests.length === 1, "帶選擇的請求");
	const selection = takedownContent(requests[0])?.violatingImages?.choice;
	assert.equal(selection?.case, "images");
	if (selection?.case !== "images") return;
	assert.deepEqual(selection.value.originalAssetIds, ["asset-2"]);
});

test("勾選沒有違規圖片會清掉已選圖片", async () => {
	const { requests } = await openDialog(IMAGES);
	await clickElement(checkbox("違規圖片 1：正面"));
	await clickElement(checkbox("沒有違規圖片"));
	assert.equal(checkbox("違規圖片 1：正面").checked, false);
	await click("確認下架");
	await until(() => requests.length === 1, "帶選擇的請求");
	assert.equal(
		takedownContent(requests[0])?.violatingImages?.choice.case,
		"none",
	);
});

test("內容已變更：顯示提示、重新載入圖片並清空選擇，再送出是新版本與新的 request_id", async () => {
	const { requests, reads } = await openDialog(IMAGES, [contentChanged()]);
	await clickElement(checkbox("違規圖片 1：正面"));
	await click("確認下架");
	await until(
		() => bodyText().includes("內容已變更，請重新載入後再處理。"),
		"版本衝突提示",
	);
	assert.equal(reads(), 2);
	assert.equal(checkbox("違規圖片 1：正面").checked, false);
	await clickElement(checkbox("違規圖片 1：正面"));
	await click("確認下架");
	await until(() => requests.length === 2, "第二次請求");
	assert.equal(takedownContent(requests[1])?.contentIdentity, "v2");
	assert.notEqual(requests[1]?.requestId, requests[0]?.requestId);
});

test("重抓到不同的內容版本：清空選擇並提示，不會沿用舊選擇送出", async () => {
	const { requests, reads, queryClient } = await openDialog(IMAGES);
	await clickElement(checkbox("違規圖片 1：正面"));
	await React.act(async () => {
		await queryClient.invalidateQueries();
	});
	await until(
		() => bodyText().includes("內容已變更，請重新載入後再處理。"),
		"版本改變的提示",
	);
	assert.equal(reads(), 2);
	assert.equal(checkbox("違規圖片 1：正面").checked, false);
	await click("確認下架");
	assert.equal(requests.length, 0);
});
