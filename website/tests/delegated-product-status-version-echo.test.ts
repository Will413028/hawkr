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
const META = { operationReason: "協助賣家調整上架狀態", notifySeller: true };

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

function patchStatusLocalCode(source: string): string {
	const start = source.indexOf("const patchStatusLocal = React.useCallback(");
	assert.notEqual(
		start,
		-1,
		"找不到 patchStatusLocal —— 它被改寫或移走了，本檔的述詞要跟著更新",
	);
	const end = source.indexOf("\t);", start);
	assert.notEqual(end, -1, "patchStatusLocal 的結尾變了，述詞要跟著更新");
	return source
		.slice(start, end)
		.replace(/\/\*[\s\S]*?\*\//g, "")
		.replace(/\/\/.*$/gm, "");
}

test("商品列表：patchStatusLocal 必須連 version 一起 patch", () => {
	const code = patchStatusLocalCode(read(PRODUCTS_PAGE));

	assert.match(code, /setItems\(/);
	assert.match(code, /setSummaryItems\(/);

	assert.match(
		code,
		/version\?: string/,
		"patchStatusLocal 不收 version ⇒ 清單留著寫入前的舊版本，第二次上下架必 9266",
	);
	assert.match(
		code,
		/\.\.\.\(version \? \{ version \} : \{\}\)/,
		"version 沒有被寫進清單項目 ⇒ 同上；且賣家路徑（undefined）必須維持不加這一欄",
	);
});

test("商品列表：版本取自本次寫入的回應，不是背景 refetch", () => {
	const source = read(PRODUCTS_PAGE);

	assert.match(
		source,
		/const written = await productRepo\.updateProductStatus\(/,
		"updateProductStatus 的回傳值被丟掉 ⇒ 第二次上下架必 9266",
	);
	assert.match(source, /patchStatusLocal\(id, target, written\.version\)/);

	const versioned =
		source.match(/patchStatusLocal\([^)]*,[^)]*,[^)]*\)/g) ?? [];
	assert.deepEqual(versioned, [
		"patchStatusLocal(id, target, written.version)",
	]);

	assert.ok(
		!/\buseSellerProducts\s*\(/.test(source),
		"訂閱 seller-products query ⇒ 背景 refetch 會把賣家這段期間的修改靜默納為己方版本，樂觀鎖從此不會擋",
	);
});
