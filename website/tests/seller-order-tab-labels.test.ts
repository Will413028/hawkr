import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("..", import.meta.url));
const read = (relativePath: string) =>
	readFileSync(join(root, relativePath), "utf8");

const closedLabel: string = JSON.parse(read("messages/zh-TW.json")).sellerOrders
	.closedTab;

const TAB_PROSE_COPIES = [
	"lib/content/seller-guide-data.ts",
	"features/seller/landing/components/SellerShowcaseCarousel.tsx",
] as const;

const TAB_ENUMERATION =
	/待出貨\s*[/／、]\s*已出貨\s*[/／、]\s*([一-鿿A-Za-z0-9]{2,6})/g;

test("第三桶含已取消，不得叫「已完成」", () => {
	assert.equal(closedLabel, "已結束");
});

test("說明文字列舉分頁時，第三格必須是第三桶的顯示名", () => {
	for (const relativePath of TAB_PROSE_COPIES) {
		const slots = [...read(relativePath).matchAll(TAB_ENUMERATION)].map(
			(m) => m[1],
		);
		assert.ok(slots.length > 0, `${relativePath} 找不到分頁列舉`);
		for (const slot of slots) {
			assert.ok(
				slot.startsWith(closedLabel),
				`${relativePath}：分頁列舉的第三格是「${slot}」，應為「${closedLabel}」`,
			);
		}
	}
});
