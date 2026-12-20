import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import {
	BadRequestSchema,
	LocalizedMessageSchema,
} from "@hawkr/api/gen/google/rpc/error_details_pb";
import {
	CatalogAdminService,
	CollectionKind,
} from "@hawkr/api/gen/hawkr/admin/catalog/v1alpha1/catalog_pb";
import { HomeBlockInputSchema } from "@hawkr/api/gen/hawkr/admin/discovery/v1alpha1/discovery_pb";
import { HomeBlockKind } from "@hawkr/api/gen/hawkr/discovery/v1alpha1/discovery_pb";
import { MoneyError } from "@hawkr/api/proto/money";
import { defaultErrorTextZhTW } from "@hawkr/ui-text/zh-TW";
import {
	CollectionPriceFormatError,
	collectionDeleteRequest,
	collectionRuleFilter,
	collectionSubmitError,
	collectionUpdateRequest,
	exactFieldErrorAtPath,
	fieldErrorAtPath,
	handleSubmitFailure,
	homeLayoutReplaceRequest,
	loadedCollectionCurrency,
	loadManualProductEntries,
	manualProductRows,
	moveHomeBlock,
	moveProductId,
	parseCollectionPrice,
	reindexHomeBlockFieldErrors,
} from "../src/app/admin/collections/collection-layout";
import { chosenCurrency } from "../src/lib/currency-choice";

test("collection update request carries the current etag", () => {
	const request = collectionUpdateRequest("collection-1", "etag-7", {
		kind: CollectionKind.RULE,
		name: "夏季商品",
	});

	assert.equal(request.etag, "etag-7");
	assert.equal(request.collectionId, "collection-1");
});

test("collection delete request carries the current etag", () => {
	const request = collectionDeleteRequest("collection-1", "etag-7");

	assert.equal(request.etag, "etag-7");
	assert.equal(request.collectionId, "collection-1");
});

test("version conflict reloads the current record", async () => {
	let reloaded = false;

	await handleSubmitFailure(
		{ kind: "conflict", metadata: {} },
		{
			onConflict: async () => {
				reloaded = true;
			},
			onFields: () => assert.fail("unexpected field error"),
			onMessage: () => assert.fail("unexpected message error"),
		},
	);

	assert.equal(reloaded, true);
});

test("server field paths map to the matching collection and layout inputs", () => {
	const fields = {
		"collection.rule_filter.category_ids": "分類不存在",
		"blocks[2].collection_id": "集合不存在",
	};

	assert.equal(
		fieldErrorAtPath(fields, "collection.rule_filter.category_ids"),
		"分類不存在",
	);
	assert.equal(
		fieldErrorAtPath(fields, "blocks[2].collection_id"),
		"集合不存在",
	);
});

test("manual collection not-found keeps the server message on the product list field", () => {
	const caught = new ConnectError("not found", Code.NotFound, undefined, [
		{
			desc: LocalizedMessageSchema,
			value: { locale: "zh-TW", message: "找不到這個商品" },
		},
	]);
	const failure = collectionSubmitError(
		caught,
		defaultErrorTextZhTW,
		CatalogAdminService.method.updateCollection,
		true,
	);

	assert.deepEqual(failure, {
		kind: "fields",
		fields: { "collection.product_ids": "找不到這個商品" },
	});
});

test("server price-format field error keeps its localized message and path", () => {
	const caught = new ConnectError("invalid", Code.InvalidArgument, undefined, [
		{
			desc: BadRequestSchema,
			value: {
				fieldViolations: [
					{
						field: "collection.rule_filter.price_min",
						localizedMessage: {
							locale: "zh-TW",
							message: "價格格式不正確",
						},
					},
				],
			},
		},
		{
			desc: LocalizedMessageSchema,
			value: { locale: "zh-TW", message: "請檢查商品篩選條件" },
		},
	]);
	const failure = collectionSubmitError(
		caught,
		defaultErrorTextZhTW,
		CatalogAdminService.method.createCollection,
		false,
	);

	assert.deepEqual(failure, {
		kind: "fields",
		fields: { "collection.rule_filter.price_min": "價格格式不正確" },
		message: "請檢查商品篩選條件",
	});
});

test("invalid integer price identifies its matching price input", () => {
	assert.throws(
		() =>
			parseCollectionPrice("12.5", "collection.rule_filter.price_max", "TWD"),
		(error) =>
			error instanceof CollectionPriceFormatError &&
			error.field === "collection.rule_filter.price_max",
	);
});

test("integer price becomes Money in the given currency", () => {
	assert.deepEqual(
		parseCollectionPrice(" 250 ", "collection.rule_filter.price_min", "TWD"),
		{ currencyCode: "TWD", units: BigInt(250), nanos: 0 },
	);
	assert.equal(
		parseCollectionPrice("", "collection.rule_filter.price_min", "TWD"),
		undefined,
	);
});

test("reordered home blocks are sent in the requested order", () => {
	const blocks = [
		{
			kind: HomeBlockKind.COLLECTION,
			collectionId: "a",
			titleZhTw: "甲",
			titleEn: "A",
		},
		{
			kind: HomeBlockKind.POSTS,
			titleZhTw: "乙",
			titleEn: "B",
		},
		{
			kind: HomeBlockKind.RECOMMENDED_SELLERS,
			titleZhTw: "丙",
			titleEn: "C",
		},
	].map((block) =>
		create(HomeBlockInputSchema, { ...block, introZhTw: "", introEn: "" }),
	);
	const reordered = moveHomeBlock(blocks, 0, 2);
	const request = homeLayoutReplaceRequest(reordered, "layout-etag");

	assert.deepEqual(
		request.blocks.map((block) => block.titleZhTw),
		["乙", "丙", "甲"],
	);
	assert.equal(request.etag, "layout-etag");
});

test("a missing product keeps its position when a neighboring row moves", async () => {
	const ids = ["product-a", "deleted-product", "product-c"];
	const entries = await loadManualProductEntries(ids, async (productId) => {
		if (productId === "deleted-product")
			throw new ConnectError("missing", Code.NotFound);
		return { id: productId, title: productId };
	});
	const rows = manualProductRows(ids, entries);
	const movedIds = moveProductId(
		rows.map(({ id }) => id),
		2,
		-1,
	);

	assert.deepEqual(movedIds, ["product-a", "product-c", "deleted-product"]);
	assert.deepEqual(
		manualProductRows(movedIds, entries).map(({ id }) => id),
		movedIds,
	);
});

test("using the latest collection resynchronizes displayed product rows", async () => {
	let entries = await loadManualProductEntries(
		["old-a", "old-b"],
		async (id) => ({
			id,
			title: id,
		}),
	);
	const latestIds = ["latest-a", "latest-missing", "latest-b"];
	entries = await loadManualProductEntries(latestIds, async (productId) => {
		if (productId === "latest-missing") return undefined;
		return { id: productId, title: productId.toUpperCase() };
	});

	assert.deepEqual(
		manualProductRows(latestIds, entries).map(({ id, title }) => [id, title]),
		[
			["latest-a", "LATEST-A"],
			["latest-missing", "商品資料無法讀取"],
			["latest-b", "LATEST-B"],
		],
	);
});

test("home block field errors follow their block when reordered or removed", () => {
	const first = { clientId: "first" };
	const second = { clientId: "second" };
	const third = { clientId: "third" };
	const errors = {
		"blocks[0]": "第一段資料有誤",
		"blocks[0].title_zh_tw": "第一段標題錯誤",
		"blocks[2].collection_id": "第三段集合錯誤",
		blocks: "至少需要一段",
	};
	const reordered = [third, first, second];
	const afterMove = reindexHomeBlockFieldErrors(
		errors,
		[first, second, third],
		reordered,
	);
	const afterRemove = reindexHomeBlockFieldErrors(afterMove, reordered, [
		third,
		second,
	]);

	assert.deepEqual(afterMove, {
		"blocks[1]": "第一段資料有誤",
		"blocks[1].title_zh_tw": "第一段標題錯誤",
		"blocks[0].collection_id": "第三段集合錯誤",
		blocks: "至少需要一段",
	});
	assert.deepEqual(afterRemove, {
		"blocks[0].collection_id": "第三段集合錯誤",
		blocks: "至少需要一段",
	});
	assert.equal(exactFieldErrorAtPath(afterMove, "blocks[1]"), "第一段資料有誤");
	assert.equal(exactFieldErrorAtPath(afterMove, "blocks"), "至少需要一段");
	assert.equal(exactFieldErrorAtPath(afterMove, "blocks[0]"), undefined);
});

test("new collection and home-layout pages do not hard-code error fallbacks", () => {
	const collectionEditor = readFileSync(
		new URL(
			"../src/app/admin/collections/CollectionEditor.tsx",
			import.meta.url,
		),
		"utf8",
	);
	const homeLayout = readFileSync(
		new URL("../src/app/admin/home-layout/page.tsx", import.meta.url),
		"utf8",
	);
	for (const source of [collectionEditor, homeLayout]) {
		assert.doesNotMatch(
			source,
			/(?:failure\.message|message)\s*\?\?\s*["'`](?:\\.|[^"'`])+["'`]/,
		);
		assert.doesNotMatch(source, /new Error\(["'`]/);
	}
});

const ruleDraft = {
	categoryIds: [],
	priceMin: "250",
	priceMax: "900",
	hashtags: "",
	hashtagMatch: "any" as const,
	storeIds: "",
	onSale: false,
};

test("saving a loaded collection sends the price currency it was loaded with", () => {
	const loaded = loadedCollectionCurrency({
		priceMin: { currencyCode: "USD", units: BigInt(2), nanos: 500000000 },
	});
	assert.equal(loaded, "USD");
	const filter = collectionRuleFilter(ruleDraft, loaded);
	assert.equal(filter.priceMin?.currencyCode, "USD");
	assert.equal(filter.priceMax?.currencyCode, "USD");
});

test("a new collection takes the currency the server offers and refuses to guess", () => {
	assert.equal(loadedCollectionCurrency(undefined), undefined);
	assert.equal(loadedCollectionCurrency({}), undefined);
	const filter = collectionRuleFilter(
		ruleDraft,
		chosenCurrency(["USD"], undefined),
	);
	assert.equal(filter.priceMin?.currencyCode, "USD");
	assert.throws(() => collectionRuleFilter(ruleDraft, undefined), MoneyError);
	const noPrice = collectionRuleFilter(
		{ ...ruleDraft, priceMin: "", priceMax: "" },
		undefined,
	);
	assert.equal(noPrice.priceMin, undefined);
});
