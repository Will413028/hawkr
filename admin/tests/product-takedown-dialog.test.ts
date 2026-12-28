import assert from "node:assert/strict";
import test from "node:test";
import { createRouterTransport } from "@connectrpc/connect";
import type { CreateMeasureRequest } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { PolicyCategory } from "@hawkr/api/gen/hawkr/common/v1alpha1/policy_category_pb";
import { SubjectKind } from "@hawkr/api/gen/hawkr/common/v1alpha1/subject_kind_pb";
import { ViolationSeverity } from "@hawkr/api/gen/hawkr/moderation/v1alpha1/moderation_pb";
import {
	byId,
	click,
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

test("商品下架送出 CONTENT_TAKEDOWN，對象、類別與理由使用表單值", async () => {
	let request: CreateMeasureRequest | undefined;
	const m = mount(
		h(ProductTakedownDialog, {
			product: { id: "product-1", name: "蜂蜜", storeId: "store-1" },
			onClose: () => {},
			onConfirm: async (value: CreateMeasureRequest) => {
				request = value;
			},
		}),
		createRouterTransport(() => {}),
	);
	await m.render({ settle: false });
	await React.act(async () => {
		setValue(byId("takedown-category"), String(PolicyCategory.MISLEADING_INFO));
		setValue(byId("takedown-severity"), String(ViolationSeverity.HIGH));
		setValue(byId("takedown-statement"), "食品安全疑慮");
		setValue(byId("takedown-note"), "已檢視商品資料");
	});
	await click("確認下架");
	await until(() => request !== undefined, "CreateMeasure 的商品請求");
	assert.equal(request?.subject?.value, "store-1");
	assert.equal(request?.statement, "食品安全疑慮");
	assert.equal(request?.note, "已檢視商品資料");
	assert.equal(request?.measure.case, "contentTakedown");
	if (request?.measure.case !== "contentTakedown") return;
	assert.deepEqual(request.measure.value.contents, [
		{ kind: SubjectKind.PRODUCT, id: "product-1" },
	]);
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
