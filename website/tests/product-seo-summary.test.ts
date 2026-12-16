import assert from "node:assert/strict";
import test from "node:test";
import { create } from "@bufbuild/protobuf";
import {
	type ProductDescriptionBlock,
	ProductDescriptionBlockSchema,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { ImageSchema } from "@hawkr/api/gen/hawkr/common/v1alpha1/image_pb";
import {
	PRODUCT_SEO_DESCRIPTION_MAX,
	type ProductSummarySource,
	productDescriptionText,
	productSeoDescription,
} from "../lib/seo/product-summary";

const paragraph = (value: string) =>
	create(ProductDescriptionBlockSchema, {
		block: { case: "paragraph", value },
	});
const image = () =>
	create(ProductDescriptionBlockSchema, {
		block: {
			case: "image",
			value: { image: create(ImageSchema, { uriTemplate: "x/{preset}" }) },
		},
	});
const bullets = (items: string[]) =>
	create(ProductDescriptionBlockSchema, {
		block: { case: "bulletList", value: { items } },
	});
const table = () =>
	create(ProductDescriptionBlockSchema, {
		block: { case: "table", value: { rows: [{ cells: ["重量", "1kg"] }] } },
	});

const trail = (...names: string[]) => names.map((name) => ({ id: name, name }));

const gift: ProductSummarySource = {
	title: "[範例優選] 文旦禮盒",
	categoryTrail: trail("水果", "柚子", "文旦"),
	store: { name: "範例優選" },
	description: [],
};

const withDescription = (description: ProductDescriptionBlock[]) => ({
	...gift,
	description,
});

test("paragraphs are quoted in reading order, images skipped", () => {
	const description = [
		paragraph("輕鬆閑飲，一點一滴"),
		image(),
		paragraph("孕育好氣色。"),
	];
	assert.equal(
		productDescriptionText(description),
		"輕鬆閑飲，一點一滴 孕育好氣色。",
	);
	assert.equal(
		productSeoDescription(withDescription(description)),
		"輕鬆閑飲，一點一滴 孕育好氣色。",
	);
});

test("bullet items count as text, tables do not", () => {
	assert.equal(
		productDescriptionText([
			paragraph("產地直送的當季文旦，果肉細緻。"),
			bullets(["常溫保存 7 天", " ", "冷藏更佳"]),
			table(),
		]),
		"產地直送的當季文旦，果肉細緻。 常溫保存 7 天、冷藏更佳",
	);
});

test("an image-only description falls back to the record's own facts", () => {
	assert.equal(
		productSeoDescription(withDescription([image(), image()])),
		"[範例優選] 文旦禮盒｜分類 水果／柚子／文旦｜由 範例優選 供應",
	);
});

test("no description and no facts degrades to the bare name, not to filler", () => {
	assert.equal(
		productSeoDescription({
			title: "高麗菜",
			categoryTrail: [],
			description: [],
		}),
		"高麗菜",
	);
});

test("a fragment too short to stand alone joins the fact line instead", () => {
	assert.equal(
		productSeoDescription({
			title: "AA",
			categoryTrail: [],
			store: { name: "xx" },
			description: [paragraph("AAA")],
		}),
		"AA｜由 xx 供應｜AAA",
	);
});

test("a repeated leaf name is not printed twice in the category path", () => {
	assert.equal(
		productSeoDescription({
			title: "鳳梨",
			categoryTrail: trail("水果", "鳳梨", "鳳梨"),
			description: [],
		}),
		"鳳梨｜分類 水果／鳳梨",
	);
});

test("long text is cut at the snippet budget with an ellipsis", () => {
	const summary = productSeoDescription({
		title: "x",
		categoryTrail: [],
		description: [paragraph("好".repeat(400))],
	});
	assert.equal(summary.length, PRODUCT_SEO_DESCRIPTION_MAX);
	assert.ok(summary.endsWith("…"));
});
