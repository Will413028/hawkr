import assert from "node:assert/strict";
import test from "node:test";
import { createOrderRepo } from "@/lib/orders/repo";

test("createOrderRepo 會把 view 送進 query —— 代行 BFF 白名單不收它", async () => {
	const seen: string[] = [];
	const fetcher = async (url: string) => {
		seen.push(url);
		return { data: { records: [], total: "0", page: "1", pageSize: "20" } };
	};

	const repo = createOrderRepo(fetcher as never, {
		root: "/orders/2685914682",
	});
	await repo.fetchOrders({ view: "seller" });

	assert.equal(seen.length, 1, "應該只打一次");
	const qs = new URL(seen[0], "http://x.local").searchParams;

	assert.equal(
		qs.get("view"),
		"seller",
		"createOrderRepo 不再送 view —— 若這是刻意的，請同步改掉 lib/orders/repo.ts " +
			"的 OrderRepo 介面註解（它現在寫著「代行實作並沒有忽略 view」）",
	);

	const allowed = new Set([
		"page",
		"page_size",
		"status",
		"keyword",
		"date_from",
		"date_to",
	]);
	const rejected = [...qs.keys()].filter((k) => !allowed.has(k));
	assert.deepEqual(
		rejected,
		["view"],
		"送出的 query 中不被代行 BFF 接受的 key 變了 —— 白名單或 repo 有一邊改過，" +
			"兩邊要一起看：app/(delegated)/adm/api/orders/[storeId]/route.ts 的 LIST_QUERY",
	);
});
