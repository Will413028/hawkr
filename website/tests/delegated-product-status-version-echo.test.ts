import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import type { ApiEnvelope } from "../lib/api/client";
import type { RepoFetcher } from "../lib/api/delegated";
import { createSellerProductRepo } from "../lib/products/seller-repo";
import { createDelegatedProductRepo } from "../lib/seller-data/delegated-repos";

const ROOT = fileURLToPath(new URL("..", import.meta.url));
const STORE_ID = "2685914682";
const META = {};

const PRODUCTS_PAGE = "features/seller-center/products/ProductsPage.tsx";

function read(file: string): string {
	return readFileSync(join(ROOT, file), "utf8");
}

function scriptedFetcher(responses: unknown[]) {
	const sent: Array<{ path: string; json?: Record<string, unknown> }> = [];
	let index = 0;
	const fetcher = (async <T>(path: string, opts: { json?: unknown } = {}) => {
		sent.push({ path, json: opts.json as Record<string, unknown> | undefined });
		const data = responses[index] ?? {};
		index += 1;
		return { code: 0, data: data as T } satisfies ApiEnvelope<T>;
	}) as RepoFetcher;
	return { sent, fetcher };
}

test("商品：連續兩次上下架時，第二次可以帶著第一次回應的版本送出", async () => {
	const { sent, fetcher } = scriptedFetcher([
		{ auditLogId: "9101", version: "13", resource: { version: "13" } },
		{ auditLogId: "9102", version: "14", resource: { version: "14" } },
	]);
	const repo = createDelegatedProductRepo(fetcher, STORE_ID);

	const published = await repo.updateProductStatus("905", "4004", {
		...META,
		expectedVersion: "12",
	});
	assert.equal(published.version, "13");

	await repo.updateProductStatus("905", "4003", {
		...META,
		expectedVersion: published.version,
	});

	assert.deepEqual(
		sent.map((call) => call.path),
		[
			`/products/${STORE_ID}/905/publish`,
			`/products/${STORE_ID}/905/unpublish`,
		],
	);
	assert.equal(sent[0]?.json?.expectedVersion, "12");
	assert.equal(sent[1]?.json?.expectedVersion, "13");
});

test("商品：回應沒有 version 時不憑空生一個出來", async () => {
	const { fetcher } = scriptedFetcher([{ auditLogId: "9103", resource: {} }]);
	const repo = createDelegatedProductRepo(fetcher, STORE_ID);

	const written = await repo.updateProductStatus("905", "4004", META);
	assert.equal(written.version, undefined);
});

test("賣家自助路徑：請求形狀與回傳語意都不因為新簽章而改變", async () => {
	const { sent, fetcher } = scriptedFetcher([{}]);
	const repo = createSellerProductRepo(fetcher);

	const written = await repo.updateProductStatus("2698", "4004");

	assert.deepEqual(sent, [
		{ path: "/app/products/2698/status", json: { status: "4004" } },
	]);
	assert.equal(written.version, undefined);
});

test("商品列表：上下架用清單列的 etag，不訂閱舊的 seller-products query", () => {
	const source = read(PRODUCTS_PAGE);

	assert.match(
		source,
		/setShelfStatus\(repo, product, shelfTarget\(target\)\)/,
	);
	assert.ok(
		!/\buseSellerProducts\s*\(/.test(source),
		"訂閱舊的 seller-products query ⇒ 清單與版本來源又分成兩套",
	);
});
