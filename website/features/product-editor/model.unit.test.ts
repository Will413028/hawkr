import { create } from "@bufbuild/protobuf";
import { SellerProductSchema } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { minorToMoney } from "@hawkr/api/proto/money";
import { describe, expect, it } from "vitest";
import { twd } from "@/tests/helpers/money";
import {
	combinations,
	draftFromProduct,
	emptyBlock,
	emptyDraft,
	newAxis,
	type ProductDraft,
	parseHashtags,
	type SkuDraft,
	toProductInput,
	validateDraft,
} from "./model";

const twdPlain = (n: number) => minorToMoney("TWD", n);

function twoAxisDraft(): ProductDraft {
	const color = newAxis();
	color.name = "Color";
	color.values = [
		{ key: "c1", text: "Red" },
		{ key: "c2", text: "Blue" },
	];
	const size = newAxis();
	size.name = "Size";
	size.values = [
		{ key: "s1", text: "S" },
		{ key: "s2", text: "M" },
	];
	return {
		...emptyDraft(),
		title: "  Tee  ",
		categoryId: "cat-1",
		hashtags: "#tee, summer  cotton",
		axes: [color, size],
		skus: {
			"c1|s1": { price: "100", compareAt: "150", stock: "3" },
			"c1|s2": { price: "110", compareAt: "", stock: "0" },
			"c2|s1": { price: "120", compareAt: "", stock: "5" },
			"c2|s2": { price: "130", compareAt: "", stock: "7" },
		},
	};
}

describe("product editor model", () => {
	it("expands two option axes into every value combination", () => {
		const combos = combinations(twoAxisDraft().axes);
		expect(combos.map((c) => [c.option1, c.option2])).toEqual([
			["Red", "S"],
			["Red", "M"],
			["Blue", "S"],
			["Blue", "M"],
		]);
	});

	it("builds the write input with axes, SKU combinations, trimmed title and hashtags", () => {
		const input = toProductInput(twoAxisDraft(), "TWD");
		expect(input.title).toBe("Tee");
		expect(input.categoryId).toBe("cat-1");
		expect(input.hashtagInputs).toEqual(["#tee", "summer", "cotton"]);
		expect(input.axes).toEqual([
			{ name: "Color", values: ["Red", "Blue"] },
			{ name: "Size", values: ["S", "M"] },
		]);
		expect(input.skus).toHaveLength(4);
		expect(input.skus?.[0]).toEqual({
			option1: "Red",
			option2: "S",
			price: twdPlain(100),
			compareAtPrice: twdPlain(150),
			initialStock: 3,
		});
		expect(input.skus?.[3]?.option2).toBe("M");
	});

	it("writes a single default SKU with empty options when there are no axes", () => {
		const draft = {
			...emptyDraft(),
			skus: { "": { price: "99", compareAt: "", stock: "2" } },
		};
		const input = toProductInput(draft, "TWD");
		expect(input.axes).toEqual([]);
		expect(input.skus).toEqual([
			{ option1: "", option2: "", price: twdPlain(99), initialStock: 2 },
		]);
	});

	it("serializes the four description block types and gallery sources", () => {
		const image = emptyBlock("image");
		if (image.type !== "image") throw new Error("unreachable");
		image.image = { ...image.image, stagedToken: "tok-1", alt: " alt " };
		const draft: ProductDraft = {
			...emptyDraft(),
			gallery: [
				{ key: "g1", previewUrl: "", stagedToken: "tok-g", alt: "" },
				{ key: "g2", previewUrl: "", assetId: "asset-1", alt: "kept" },
			],
			description: [
				{ key: "b1", type: "paragraph", text: " hello " },
				image,
				{ key: "b3", type: "list", items: ["a", "b"] },
				{
					key: "b4",
					type: "table",
					rows: [
						["1", "2"],
						["3", "4"],
					],
				},
			],
		};
		const input = toProductInput(draft, "TWD");
		expect(input.gallery).toEqual([
			{ source: { case: "stagedToken", value: "tok-g" }, alt: "" },
			{ source: { case: "assetId", value: "asset-1" }, alt: "kept" },
		]);
		expect(input.description).toEqual([
			{ block: { case: "paragraph", value: "hello" } },
			{
				block: {
					case: "image",
					value: {
						source: { case: "stagedToken", value: "tok-1" },
						alt: "alt",
					},
				},
			},
			{ block: { case: "bulletList", value: { items: ["a", "b"] } } },
			{
				block: {
					case: "table",
					value: { rows: [{ cells: ["1", "2"] }, { cells: ["3", "4"] }] },
				},
			},
		]);
	});

	it("loads a seller product back into a draft that writes the same combinations and keeps existing stock locked", () => {
		const product = create(SellerProductSchema, {
			id: "p1",
			title: "Mug",
			categoryId: "cat-2",
			axes: [{ name: "Color", values: ["Red", "Blue"] }],
			skus: [
				{ id: "k1", option1: "Red", price: twd(50), stockQty: 4 },
				{
					id: "k2",
					option1: "Blue",
					price: twd(60),
					compareAtPrice: twd(80),
					stockQty: 9,
				},
			],
			gallery: [{ assetId: "asset-9", alt: "front" }],
			hashtags: [{ name: "mug", display: "Mug" }],
			lowStockThreshold: 3,
		});
		const draft = draftFromProduct(product);
		expect(draft.hashtags).toBe("Mug");
		expect(draft.lowStockThreshold).toBe("3");
		expect(draft.shippingProfileId).toBe("");
		expect(toProductInput(draft, "TWD")).not.toHaveProperty(
			"shippingProfileId",
		);
		expect(
			toProductInput({ ...draft, shippingProfileId: "7" }, "TWD")
				.shippingProfileId,
		).toBe("7");
		const input = toProductInput(draft, "TWD");
		expect(input.skus).toEqual([
			{ option1: "Red", option2: "", price: twdPlain(50), initialStock: 4 },
			{
				option1: "Blue",
				option2: "",
				price: twdPlain(60),
				compareAtPrice: twdPlain(80),
				initialStock: 9,
			},
		]);
		expect(input.gallery).toEqual([
			{ source: { case: "assetId", value: "asset-9" }, alt: "front" },
		]);
		expect(input.lowStockThreshold).toBe(3);
	});

	it("ignores a typed stock for an existing combination and sends the stored quantity", () => {
		const product = create(SellerProductSchema, {
			axes: [{ name: "Color", values: ["Red"] }],
			skus: [{ id: "k1", option1: "Red", price: twd(50), stockQty: 4 }],
		});
		const draft = draftFromProduct(product);
		const key = Object.keys(draft.skus)[0] as string;
		draft.skus[key] = { ...(draft.skus[key] as SkuDraft), stock: "99" };
		expect(toProductInput(draft, "TWD").skus?.[0]?.initialStock).toBe(4);
	});

	it("parses hashtags split on whitespace and commas", () => {
		expect(parseHashtags(" a,b  c，d、e ")).toEqual(["a", "b", "c", "d", "e"]);
	});

	it("reports missing required fields and invalid prices", () => {
		const codes = validateDraft(emptyDraft()).map((i) => i.code);
		expect(codes).toContain("titleRequired");
		expect(codes).toContain("categoryRequired");
		expect(codes).toContain("priceInvalid");
	});

	it("rejects a compare-at price that is not above the price and duplicate axis values", () => {
		const draft = twoAxisDraft();
		draft.skus["c1|s1"] = { price: "100", compareAt: "100", stock: "0" };
		draft.axes = draft.axes.map((a, i) =>
			i === 0
				? { ...a, values: a.values.map((v) => ({ ...v, text: "Red" })) }
				: a,
		);
		const codes = validateDraft(draft).map((i) => i.code);
		expect(codes).toContain("compareAtInvalid");
		expect(codes).toContain("axisValueDuplicate");
	});

	it("requires a gallery image only for an active product", () => {
		const draft = twoAxisDraft();
		expect(validateDraft(draft).map((i) => i.code)).not.toContain(
			"galleryRequiredForActive",
		);
		expect(validateDraft(draft, { active: true }).map((i) => i.code)).toContain(
			"galleryRequiredForActive",
		);
	});
});
