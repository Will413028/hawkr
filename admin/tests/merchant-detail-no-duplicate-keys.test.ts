import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";

const PAGE = "src/app/admin/merchants/[id]/page.tsx";

test("商家詳情頁不把 store.accountId 當成兄弟元件的 key", async () => {
	const src = await readFile(PAGE, "utf8");
	assert.doesNotMatch(src, /key=\{store\.accountId\}/u);
});

test("換店重置仍由外層 MerchantDetail 的 key 負責", async () => {
	const src = await readFile(PAGE, "utf8");
	assert.match(src, /<MerchantDetail key=\{params\.id\}/u);
});
