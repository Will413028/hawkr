import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const ROOT = fileURLToPath(new URL("..", import.meta.url));

const PRODUCTS_PAGE = "features/seller-center/products/ProductsPage.tsx";

function read(file: string): string {
	return readFileSync(join(ROOT, file), "utf8");
}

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
