import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import {
	SELLER_ORDER_TAB_LABEL,
	type SellerOrderTabKey,
} from "../features/seller-center/orders/orderTabs";

const STATUS_50_LABEL = "已完成";

test("第三桶不得叫「已完成」——它含已取消/已退款，那個詞是 OrderStatus 50 專屬", () => {
	assert.notEqual(
		SELLER_ORDER_TAB_LABEL.completed,
		STATUS_50_LABEL,
		"第三桶含 cancelled(80)/refunded(70)，叫「已完成」會被讀成成交數",
	);
	assert.equal(SELLER_ORDER_TAB_LABEL.completed, "已結束");
});

test("四個桶各有標籤且互不重複（重複＝畫面上兩張卡同名，無法分辨）", () => {
	const keys: ReadonlyArray<SellerOrderTabKey> = [
		"pending",
		"in_transit",
		"completed",
		"aftersale",
	];
	for (const key of keys) {
		assert.ok(SELLER_ORDER_TAB_LABEL[key]?.length > 0, `${key} 缺少顯示名`);
	}
	const labels = keys.map((k) => SELLER_ORDER_TAB_LABEL[k]);
	assert.equal(new Set(labels).size, keys.length, "桶的顯示名重複");
});

const TAB_PROSE_COPIES = [
	"lib/content/seller-guide-data.ts",
	"features/seller/landing/components/SellerShowcaseCarousel.tsx",
] as const;

const TAB_ENUMERATION =
	/待出貨\s*[/／、]\s*配送中\s*[/／、]\s*([一-鿿A-Za-z0-9]{2,6})/g;

test("說明文字列舉分頁時，第三格必須是 SELLER_ORDER_TAB_LABEL.completed", () => {
	const root = fileURLToPath(new URL("..", import.meta.url));
	for (const relativePath of TAB_PROSE_COPIES) {
		const text = readFileSync(join(root, relativePath), "utf8");
		const slots = [...text.matchAll(TAB_ENUMERATION)].map((m) => m[1]);
		assert.ok(
			slots.length > 0,
			`${relativePath} 找不到分頁列舉；若它真的不再列舉，請從 TAB_PROSE_COPIES 移除並說明`,
		);
		for (const slot of slots) {
			assert.ok(
				slot.startsWith(SELLER_ORDER_TAB_LABEL.completed),
				`${relativePath}：分頁列舉的第三格是「${slot}」，應為「${SELLER_ORDER_TAB_LABEL.completed}」`,
			);
		}
	}
});
