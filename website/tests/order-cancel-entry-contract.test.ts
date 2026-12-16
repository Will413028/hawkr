import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import path from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { canBuyerCancelOrder } from "@/lib/orders/repo";
import { STATUS_LABEL } from "@/lib/orders/types";

const root = fileURLToPath(new URL("..", import.meta.url));
const read = (relativePath: string) =>
	readFileSync(path.join(root, relativePath), "utf8");
const stripComments = (source: string) =>
	source.replace(/\/\*[\s\S]*?\*\//g, "").replace(/\/\/[^\n]*/g, "");

const DETAIL = "features/account/screens/orders/OrderDetailClient.tsx";

test("只有待付款訂單可由買家取消（對齊 order-service 的 cancelOrder）", () => {
	assert.equal(canBuyerCancelOrder({ status: "pending_payment" }), true);

	for (const status of Object.keys(STATUS_LABEL)) {
		if (status === "pending_payment") continue;
		assert.equal(
			canBuyerCancelOrder({ status }),
			false,
			`狀態 ${status} 不該出現取消鍵——後端只接受 PENDING_PAYMENT`,
		);
	}

	assert.equal(canBuyerCancelOrder(null), false);
	assert.equal(canBuyerCancelOrder(undefined), false);
});

test("買家訂單詳情不得再用 order.canCancel 當閘門", () => {
	const source = stripComments(read(DETAIL));
	assert.ok(
		!/\.canCancel\b/.test(source),
		"訂單詳情又讀了後端不存在的 canCancel ⇒ 取消鍵會靜默消失（#3018）",
	);
});

test("說了「或選擇取消」，就要有一顆真的會取消的鍵", () => {
	const source = stripComments(read(DETAIL));
	assert.ok(
		read(DETAIL).includes("或選擇取消"),
		"文案改了就把這一條一起改——本測試守的是文案與入口共存，不是那句話本身",
	);
	assert.ok(
		/canBuyerCancelOrder\(order\)\s*\?\s*\(?\s*<Button/.test(source) ||
			/canCancel\s*\?\s*\(?\s*<Button/.test(source),
		"待付款橫幅裡沒有以 canBuyerCancelOrder 閘門的取消鍵",
	);
	assert.ok(/onClick=\{onCancel\}/.test(source), "取消鍵沒有接上 onCancel");
	assert.ok(
		/await cancelOrder\(order\.orderNo\)/.test(source),
		"handleCancel 沒有呼叫 cancelOrder ⇒ 按鈕按下去什麼都不會發生",
	);
});
