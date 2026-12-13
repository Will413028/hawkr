import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import {
	CategorySchema,
	ProductStatus,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import {
	categoryLabel,
	categoryNames,
	PRODUCT_PAGE_SIZE,
	parseProductListState,
	productListRequest,
	productListSearch,
	storeLabel,
	storeNames,
	tokensFromCursor,
} from "../src/app/admin/products/product-list";
import { firstPage, nextPage, previousPage } from "../src/lib/keyset-pages";
import { unknownText } from "../src/lib/ui-text";

test("第一頁的請求不帶游標，翻到下一頁帶上一頁回的游標", () => {
	const base = { query: "", status: ProductStatus.UNSPECIFIED };
	assert.equal(
		productListRequest({ ...base, tokens: firstPage() }).pageToken,
		"",
	);
	const second = nextPage(firstPage(), "token-from-page-1");
	assert.equal(
		productListRequest({ ...base, tokens: second }).pageToken,
		"token-from-page-1",
	);
	const third = nextPage(second, "token-from-page-2");
	assert.equal(
		productListRequest({ ...base, tokens: third }).pageToken,
		"token-from-page-2",
	);
	assert.equal(
		productListRequest({ ...base, tokens: previousPage(third) }).pageToken,
		"token-from-page-1",
	);
});

test("請求帶關鍵字、狀態篩選、店家與固定頁大小", () => {
	const request = productListRequest({
		query: "山藥",
		status: ProductStatus.ARCHIVED,
		storeId: "42",
		tokens: firstPage(),
	});
	assert.equal(request.query, "山藥");
	assert.equal(request.status, ProductStatus.ARCHIVED);
	assert.equal(request.storeId, "42");
	assert.equal(request.pageSize, PRODUCT_PAGE_SIZE);
	assert.equal(
		productListRequest({
			query: "",
			status: ProductStatus.UNSPECIFIED,
			tokens: firstPage(),
		}).storeId,
		"",
	);
});

test("游標進網址：寫出再讀回得到同一個狀態，載入時從網址的游標接續", () => {
	const state = {
		query: "山藥",
		status: ProductStatus.ACTIVE,
		cursor: "abc.def_-",
	};
	const search = productListSearch(state);
	assert.deepEqual(parseProductListState(new URLSearchParams(search)), state);
	assert.deepEqual(tokensFromCursor("abc.def_-"), ["", "abc.def_-"]);
	assert.deepEqual(tokensFromCursor(""), firstPage());
	assert.equal(
		productListSearch({
			query: "",
			status: ProductStatus.UNSPECIFIED,
			cursor: "",
		}),
		"",
	);
});

test("網址的 status 不認得時當成不篩選", () => {
	assert.equal(
		parseProductListState(new URLSearchParams("status=bogus")).status,
		ProductStatus.UNSPECIFIED,
	);
	assert.equal(
		parseProductListState(new URLSearchParams("status=draft")).status,
		ProductStatus.DRAFT,
	);
});

test("分類名稱由整棵樹對照 category_id，葉節點帶上層名稱，對不到顯示未知", () => {
	const tree = [
		create(CategorySchema, {
			id: "top",
			name: "生鮮",
			children: [create(CategorySchema, { id: "leaf", name: "蔬菜" })],
		}),
	];
	const names = categoryNames(tree);
	assert.equal(categoryLabel(names, "top"), "生鮮");
	assert.equal(categoryLabel(names, "leaf"), "生鮮 / 蔬菜");
	assert.equal(categoryLabel(names, "gone"), unknownText());
});

test("店名由 BatchGetStores 對照 store_id，店名空白或讀不到時顯示 store_id", () => {
	const names = storeNames([
		{ id: "1", storeName: "小農" },
		{ id: "2", storeName: "" },
	]);
	assert.equal(storeLabel(names, "1"), "小農");
	assert.equal(storeLabel(names, "2"), "2");
	assert.equal(storeLabel(names, "3"), "3");
});
