import assert from "node:assert/strict";
import test from "node:test";
import { create, equals } from "@bufbuild/protobuf";
import {
	type BannerAction,
	BannerAction_PopupSchema,
	BannerActionSchema,
} from "@hawkr/api/gen/hawkr/content/v1alpha1/content_pb";
import {
	actionFromProto,
	actionToProto,
	BANNER_ACTION_TYPES,
} from "../src/components/banner/action";

const SHAPES: Record<string, BannerAction> = {
	popup: create(BannerActionSchema, {
		kind: { case: "popup", value: create(BannerAction_PopupSchema) },
	}),
	url: create(BannerActionSchema, {
		kind: { case: "url", value: "https://example.com/promotion" },
	}),
	product: create(BannerActionSchema, {
		kind: { case: "productId", value: "0190f2a4-7c3e-7b1a-8d2f-5a6b7c8d9e0f" },
	}),
	post: create(BannerActionSchema, {
		kind: { case: "postId", value: "7398765432109876543" },
	}),
};

test("round-trip：載入既有 action → 原封不動存檔 → 送出的與載入時相同", () => {
	for (const [name, action] of Object.entries(SHAPES)) {
		const out = actionToProto(actionFromProto(action));
		assert.ok(
			equals(BannerActionSchema, out, action),
			`${name}: 原封不動存檔後 action 應與載入時相同`,
		);
	}
});

test("round-trip 涵蓋所有合法 type（新增 type 忘了補分支會轉紅）", () => {
	assert.deepEqual(Object.keys(SHAPES).sort(), [...BANNER_ACTION_TYPES].sort());
});

test("actionToProto 永遠帶 kind", () => {
	for (const action of Object.values(SHAPES)) {
		assert.ok(actionToProto(actionFromProto(action)).kind.case);
	}
});

test("值留空時照樣帶 kind（空字串），由伺服器以欄位錯誤擋下，不會變成空的 action", () => {
	const cases = [
		["url", "url"],
		["product", "productId"],
		["post", "postId"],
	] as const;
	for (const [actionType, kindCase] of cases) {
		const out = actionToProto({ actionType, actionUrl: "  ", actionId: " " });
		assert.deepEqual(out.kind, { case: kindCase, value: "" }, actionType);
	}
});

test("送出時去掉值前後的空白", () => {
	const out = actionToProto({
		actionType: "url",
		actionUrl: "  https://example.com/x  ",
		actionId: "",
	});
	assert.deepEqual(out.kind, { case: "url", value: "https://example.com/x" });
});

test("讀回：沒有 action（或 oneof 沒有值）退回預設 popup，存檔會正規化成合法的 popup", () => {
	const expected = { actionType: "popup", actionUrl: "", actionId: "" };
	assert.deepEqual(actionFromProto(undefined), expected);
	assert.deepEqual(actionFromProto(create(BannerActionSchema)), expected);
	assert.equal(actionToProto(actionFromProto(undefined)).kind.case, "popup");
});
