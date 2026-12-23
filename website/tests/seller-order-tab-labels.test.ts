import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("..", import.meta.url));
const read = (relativePath: string) =>
	readFileSync(join(root, relativePath), "utf8");

const messages = JSON.parse(read("messages/zh-TW.json"));
const closedLabel: string = messages.sellerOrders.closedTab;

const help = JSON.parse(read("lib/content/help/zh-TW.json"));

const TAB_PROSE_COPIES: Record<string, string> = {
	guideOrderTabs: help.guide.chapters.ch5.items["s5-1"].steps.tabs,
	faqOrderTabs: help.faq.categories.order.items.view.a,
	showcaseOrders: messages.content.showcaseOrders,
};

const TAB_ENUMERATION =
	/待出貨\s*[/／、]\s*已出貨\s*[/／、]\s*([一-鿿A-Za-z0-9]{2,6})/g;

test("第三桶含已取消，不得叫「已完成」", () => {
	assert.equal(closedLabel, "已結束");
});

test("說明文字列舉分頁時，第三格必須是第三桶的顯示名", () => {
	for (const [key, text] of Object.entries(TAB_PROSE_COPIES)) {
		const slots = [...text.matchAll(TAB_ENUMERATION)].map((m) => m[1]);
		assert.ok(slots.length > 0, `${key} 找不到分頁列舉`);
		for (const slot of slots) {
			assert.ok(
				slot.startsWith(closedLabel),
				`${key}：分頁列舉的第三格是「${slot}」，應為「${closedLabel}」`,
			);
		}
	}
});
