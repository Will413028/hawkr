import type { SellerProduct } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import { minorToMoney } from "@hawkr/api/proto/money";
import {
	CATALOG_BULLET_LIST_ITEMS_MAX_ITEMS,
	CATALOG_BULLET_LIST_ITEMS_MAX_RUNES,
	CATALOG_IMAGE_INPUT_ALT_MAX_RUNES,
	CATALOG_OPTION_AXIS_INPUT_NAME_MAX_RUNES,
	CATALOG_OPTION_AXIS_INPUT_VALUES_MAX_ITEMS,
	CATALOG_OPTION_AXIS_INPUT_VALUES_MAX_RUNES,
	CATALOG_PRODUCT_FILTER_HASHTAGS_MAX_ITEMS,
	CATALOG_PRODUCT_INPUT_AXES_MAX_ITEMS,
	CATALOG_PRODUCT_INPUT_DESCRIPTION_MAX_IMAGE_ITEMS,
	CATALOG_PRODUCT_INPUT_DESCRIPTION_MAX_ITEMS,
	CATALOG_PRODUCT_INPUT_DESCRIPTION_MAX_TOTAL_RUNES,
	CATALOG_PRODUCT_INPUT_GALLERY_MAX_ITEMS,
	CATALOG_PRODUCT_INPUT_SKUS_MAX_ITEMS,
	CATALOG_PRODUCT_INPUT_TITLE_MAX_RUNES,
	CATALOG_TABLE_ROW_CELLS_MAX_ITEMS,
	CATALOG_TABLE_ROW_CELLS_MAX_RUNES,
	CATALOG_TABLE_ROWS_MAX_ITEMS,
} from "@hawkr/ui-text/limits";
import { imageUri } from "@/lib/media/image";
import { minorUnits, minorUnitsOrZero } from "@/lib/money/minor-units";
import type { ProductInput } from "@/lib/products/repo";
import type messages from "@/messages/zh-TW.json";

export const LOW_STOCK_THRESHOLD_MAX = 9999;

export const LIMITS = {
	titleRunes: CATALOG_PRODUCT_INPUT_TITLE_MAX_RUNES,
	galleryItems: CATALOG_PRODUCT_INPUT_GALLERY_MAX_ITEMS,
	blocks: CATALOG_PRODUCT_INPUT_DESCRIPTION_MAX_ITEMS,
	descriptionRunes: CATALOG_PRODUCT_INPUT_DESCRIPTION_MAX_TOTAL_RUNES,
	descriptionImages: CATALOG_PRODUCT_INPUT_DESCRIPTION_MAX_IMAGE_ITEMS,
	axes: CATALOG_PRODUCT_INPUT_AXES_MAX_ITEMS,
	skus: CATALOG_PRODUCT_INPUT_SKUS_MAX_ITEMS,
	axisNameRunes: CATALOG_OPTION_AXIS_INPUT_NAME_MAX_RUNES,
	axisValues: CATALOG_OPTION_AXIS_INPUT_VALUES_MAX_ITEMS,
	axisValueRunes: CATALOG_OPTION_AXIS_INPUT_VALUES_MAX_RUNES,
	listItems: CATALOG_BULLET_LIST_ITEMS_MAX_ITEMS,
	listItemRunes: CATALOG_BULLET_LIST_ITEMS_MAX_RUNES,
	tableRows: CATALOG_TABLE_ROWS_MAX_ITEMS,
	tableCells: CATALOG_TABLE_ROW_CELLS_MAX_ITEMS,
	tableCellRunes: CATALOG_TABLE_ROW_CELLS_MAX_RUNES,
	altRunes: CATALOG_IMAGE_INPUT_ALT_MAX_RUNES,
	hashtags: CATALOG_PRODUCT_FILTER_HASHTAGS_MAX_ITEMS,
} as const;

export interface ImageDraft {
	key: string;
	previewUrl: string;
	assetId?: string;
	stagedToken?: string;
	alt: string;
}

export type BlockDraft =
	| { key: string; type: "paragraph"; text: string }
	| { key: string; type: "image"; image: ImageDraft }
	| { key: string; type: "list"; items: string[] }
	| { key: string; type: "table"; rows: string[][] };

export type BlockType = BlockDraft["type"];

export interface ValueDraft {
	key: string;
	text: string;
}

export interface AxisDraft {
	key: string;
	name: string;
	values: ValueDraft[];
}

export interface SkuDraft {
	price: string;
	compareAt: string;
	stock: string;
	existing?: { option1: string; option2: string; stockQty: number };
}

export interface ProductDraft {
	title: string;
	categoryId: string;
	hashtags: string;
	gallery: ImageDraft[];
	description: BlockDraft[];
	axes: AxisDraft[];
	skus: Record<string, SkuDraft>;
	lowStockThreshold: string;
	shippingProfileId: string;
}

export interface Combination {
	key: string;
	option1: string;
	option2: string;
}

type IssueCode = keyof (typeof messages)["productEditor"]["issues"];

export interface EditorIssue {
	code: IssueCode;
	path: string;
	params?: Record<string, string | number>;
}

let seq = 0;

export function nextKey(prefix: string): string {
	seq += 1;
	return `${prefix}-${seq}`;
}

export function runes(text: string): number {
	return [...text].length;
}

export function blankSku(): SkuDraft {
	return { price: "", compareAt: "", stock: "0" };
}

export function emptyDraft(): ProductDraft {
	return {
		title: "",
		categoryId: "",
		hashtags: "",
		gallery: [],
		description: [],
		axes: [],
		skus: { "": blankSku() },
		lowStockThreshold: "",
		shippingProfileId: "",
	};
}

export function emptyBlock(type: BlockType): BlockDraft {
	const key = nextKey("block");
	switch (type) {
		case "paragraph":
			return { key, type, text: "" };
		case "image":
			return {
				key,
				type,
				image: { key: nextKey("image"), previewUrl: "", alt: "" },
			};
		case "list":
			return { key, type, items: [""] };
		case "table":
			return { key, type, rows: [["", ""]] };
	}
}

export function newAxis(): AxisDraft {
	return {
		key: nextKey("axis"),
		name: "",
		values: [{ key: nextKey("value"), text: "" }],
	};
}

export function combinations(axes: readonly AxisDraft[]): Combination[] {
	const [first, second] = axes;
	if (!first) return [{ key: "", option1: "", option2: "" }];
	if (!second) {
		return first.values.map((v) => ({
			key: v.key,
			option1: v.text.trim(),
			option2: "",
		}));
	}
	return first.values.flatMap((a) =>
		second.values.map((b) => ({
			key: `${a.key}|${b.key}`,
			option1: a.text.trim(),
			option2: b.text.trim(),
		})),
	);
}

export function skuFor(draft: ProductDraft, key: string): SkuDraft {
	return draft.skus[key] ?? blankSku();
}

export function stockLocked(sku: SkuDraft, combo: Combination): boolean {
	return (
		sku.existing !== undefined &&
		sku.existing.option1 === combo.option1 &&
		sku.existing.option2 === combo.option2
	);
}

export function parseHashtags(raw: string): string[] {
	return raw.split(/[\s,，、]+/u).filter((t) => t !== "");
}

function imageDraftFromProduct(
	image: NonNullable<SellerProduct["gallery"][number]>,
): ImageDraft {
	return {
		key: nextKey("image"),
		previewUrl: imageUri(image.image, "thumb") ?? "",
		assetId: image.assetId,
		alt: image.alt,
	};
}

export function draftFromProduct(product: SellerProduct): ProductDraft {
	const axes: AxisDraft[] = product.axes.map((a) => ({
		key: nextKey("axis"),
		name: a.name,
		values: a.values.map((text) => ({ key: nextKey("value"), text })),
	}));
	const skus: Record<string, SkuDraft> = {};
	for (const sku of product.skus) {
		const [first, second] = axes;
		let key = "";
		if (first) {
			const a = first.values.find((v) => v.text === sku.option1);
			const b = second?.values.find((v) => v.text === sku.option2);
			key = second ? `${a?.key ?? ""}|${b?.key ?? ""}` : (a?.key ?? "");
		}
		skus[key] = {
			price: minorUnitsOrZero(sku.price).toString(),
			compareAt:
				sku.compareAtPrice === undefined
					? ""
					: minorUnits(sku.compareAtPrice).toString(),
			stock: String(sku.stockQty),
			existing: {
				option1: sku.option1,
				option2: sku.option2,
				stockQty: sku.stockQty,
			},
		};
	}
	const description: BlockDraft[] = product.description.flatMap(
		(b): BlockDraft[] => {
			const key = nextKey("block");
			switch (b.block.case) {
				case "paragraph":
					return [{ key, type: "paragraph", text: b.block.value }];
				case "image":
					return [
						{ key, type: "image", image: imageDraftFromProduct(b.block.value) },
					];
				case "bulletList":
					return [{ key, type: "list", items: [...b.block.value.items] }];
				case "table":
					return [
						{
							key,
							type: "table",
							rows: b.block.value.rows.map((r) => [...r.cells]),
						},
					];
				default:
					return [];
			}
		},
	);
	return {
		title: product.title,
		categoryId: product.categoryId,
		hashtags: product.hashtags.map((h) => h.display || h.name).join(" "),
		gallery: product.gallery.map(imageDraftFromProduct),
		description,
		axes,
		skus,
		lowStockThreshold:
			product.lowStockThreshold === undefined
				? ""
				: String(product.lowStockThreshold),
		shippingProfileId: product.shippingProfileId ?? "",
	};
}

function imageInput(image: ImageDraft) {
	return image.stagedToken
		? {
				source: { case: "stagedToken" as const, value: image.stagedToken },
				alt: image.alt.trim(),
			}
		: {
				source: { case: "assetId" as const, value: image.assetId ?? "" },
				alt: image.alt.trim(),
			};
}

function toBlockInput(
	b: BlockDraft,
): NonNullable<ProductInput["description"]>[number] {
	switch (b.type) {
		case "paragraph":
			return { block: { case: "paragraph", value: b.text.trim() } };
		case "image":
			return { block: { case: "image", value: imageInput(b.image) } };
		case "list":
			return {
				block: {
					case: "bulletList",
					value: { items: b.items.map((i) => i.trim()) },
				},
			};
		case "table":
			return {
				block: {
					case: "table",
					value: {
						rows: b.rows.map((r) => ({ cells: r.map((c) => c.trim()) })),
					},
				},
			};
	}
}

export function toProductInput(
	draft: ProductDraft,
	currency: string,
): ProductInput {
	const skus = combinations(draft.axes).map((combo) => {
		const sku = skuFor(draft, combo.key);
		const locked = stockLocked(sku, combo);
		return {
			option1: combo.option1,
			option2: combo.option2,
			price: minorToMoney(
				currency,
				BigInt(sku.price.trim() === "" ? 0 : sku.price.trim()),
			),
			...(sku.compareAt.trim() === ""
				? {}
				: {
						compareAtPrice: minorToMoney(
							currency,
							BigInt(sku.compareAt.trim()),
						),
					}),
			initialStock: locked
				? (sku.existing?.stockQty ?? 0)
				: Number(sku.stock.trim() === "" ? 0 : sku.stock.trim()),
		};
	});
	return {
		title: draft.title.trim(),
		categoryId: draft.categoryId,
		hashtagInputs: parseHashtags(draft.hashtags),
		gallery: draft.gallery.map(imageInput),
		description: draft.description.map(toBlockInput),
		axes: draft.axes.map((a) => ({
			name: a.name.trim(),
			values: a.values.map((v) => v.text.trim()),
		})),
		skus,
		...(draft.lowStockThreshold.trim() === ""
			? {}
			: { lowStockThreshold: Number(draft.lowStockThreshold.trim()) }),
		...(draft.shippingProfileId === ""
			? {}
			: { shippingProfileId: draft.shippingProfileId }),
	};
}

const DIGITS = /^\d+$/;

function issue(
	code: IssueCode,
	path: string,
	params?: Record<string, string | number>,
): EditorIssue {
	return { code, path, params };
}

function blockText(b: BlockDraft): number {
	switch (b.type) {
		case "paragraph":
			return runes(b.text.trim());
		case "list":
			return b.items.reduce((n, i) => n + runes(i.trim()), 0);
		case "table":
			return b.rows.reduce(
				(n, r) => n + r.reduce((m, c) => m + runes(c.trim()), 0),
				0,
			);
		case "image":
			return 0;
	}
}

function validateDescription(blocks: readonly BlockDraft[]): EditorIssue[] {
	const out: EditorIssue[] = [];
	if (blocks.length > LIMITS.blocks) {
		out.push(issue("blocksMax", "description", { max: LIMITS.blocks }));
	}
	if (
		blocks.filter((b) => b.type === "image").length > LIMITS.descriptionImages
	) {
		out.push(
			issue("descriptionImagesMax", "description", {
				max: LIMITS.descriptionImages,
			}),
		);
	}
	if (blocks.reduce((n, b) => n + blockText(b), 0) > LIMITS.descriptionRunes) {
		out.push(
			issue("descriptionRunesMax", "description", {
				max: LIMITS.descriptionRunes,
			}),
		);
	}
	blocks.forEach((b, i) => {
		const path = `description[${i}]`;
		const at = i + 1;
		if (b.type === "paragraph" && b.text.trim() === "") {
			out.push(issue("paragraphEmpty", path, { n: at }));
		}
		if (b.type === "image") {
			if (!b.image.stagedToken && !b.image.assetId) {
				out.push(issue("blockImageMissing", path, { n: at }));
			}
			if (runes(b.image.alt) > LIMITS.altRunes) {
				out.push(issue("altMax", path, { n: at, max: LIMITS.altRunes }));
			}
		}
		if (b.type === "list") {
			if (b.items.length > LIMITS.listItems) {
				out.push(issue("listItemsMax", path, { n: at, max: LIMITS.listItems }));
			}
			if (b.items.some((x) => x.trim() === "")) {
				out.push(issue("listItemEmpty", path, { n: at }));
			}
			if (b.items.some((x) => runes(x.trim()) > LIMITS.listItemRunes)) {
				out.push(
					issue("listItemRunesMax", path, { n: at, max: LIMITS.listItemRunes }),
				);
			}
		}
		if (b.type === "table") {
			if (b.rows.length > LIMITS.tableRows) {
				out.push(issue("tableRowsMax", path, { n: at, max: LIMITS.tableRows }));
			}
			if (b.rows.some((r) => r.length > LIMITS.tableCells)) {
				out.push(
					issue("tableCellsMax", path, { n: at, max: LIMITS.tableCells }),
				);
			}
			if (b.rows.some((r) => r.length !== b.rows[0]?.length)) {
				out.push(issue("tableRagged", path, { n: at }));
			}
			if (b.rows.some((r) => r.some((c) => c.trim() === ""))) {
				out.push(issue("tableCellEmpty", path, { n: at }));
			}
			if (
				b.rows.some((r) =>
					r.some((c) => runes(c.trim()) > LIMITS.tableCellRunes),
				)
			) {
				out.push(
					issue("tableCellRunesMax", path, {
						n: at,
						max: LIMITS.tableCellRunes,
					}),
				);
			}
		}
	});
	return out;
}

function validateAxes(axes: readonly AxisDraft[]): EditorIssue[] {
	const out: EditorIssue[] = [];
	const names = new Set<string>();
	axes.forEach((a, i) => {
		const path = `axes[${i}]`;
		const at = i + 1;
		const name = a.name.trim();
		if (name === "") out.push(issue("axisNameRequired", path, { n: at }));
		if (runes(name) > LIMITS.axisNameRunes) {
			out.push(
				issue("axisNameMax", path, { n: at, max: LIMITS.axisNameRunes }),
			);
		}
		if (name !== "" && names.has(name)) {
			out.push(issue("axisNameDuplicate", path, { n: at }));
		}
		names.add(name);
		if (a.values.length > LIMITS.axisValues) {
			out.push(issue("axisValuesMax", path, { n: at, max: LIMITS.axisValues }));
		}
		const seen = new Set<string>();
		for (const v of a.values) {
			const text = v.text.trim();
			if (text === "") out.push(issue("axisValueRequired", path, { n: at }));
			else if (seen.has(text)) {
				out.push(issue("axisValueDuplicate", path, { n: at, value: text }));
			}
			if (runes(text) > LIMITS.axisValueRunes) {
				out.push(
					issue("axisValueMax", path, { n: at, max: LIMITS.axisValueRunes }),
				);
			}
			seen.add(text);
		}
	});
	return out;
}

function validateSkus(draft: ProductDraft): EditorIssue[] {
	const out: EditorIssue[] = [];
	const combos = combinations(draft.axes);
	if (combos.length > LIMITS.skus) {
		out.push(issue("skusMax", "skus", { max: LIMITS.skus }));
	}
	combos.forEach((combo, i) => {
		const sku = skuFor(draft, combo.key);
		const path = `skus[${i}]`;
		const label = [combo.option1, combo.option2].filter(Boolean).join(" / ");
		const params = { sku: label === "" ? String(i + 1) : label };
		const price = sku.price.trim();
		if (!DIGITS.test(price) || BigInt(price) <= BigInt(0)) {
			out.push(issue("priceInvalid", path, params));
		} else if (sku.compareAt.trim() !== "") {
			const compare = sku.compareAt.trim();
			if (!DIGITS.test(compare) || BigInt(compare) <= BigInt(price)) {
				out.push(issue("compareAtInvalid", path, params));
			}
		}
		if (
			!stockLocked(sku, combo) &&
			(!DIGITS.test(sku.stock.trim()) || Number(sku.stock.trim()) > 2147483647)
		) {
			out.push(issue("stockInvalid", path, params));
		}
	});
	return out;
}

export function validateDraft(
	draft: ProductDraft,
	opts: { active?: boolean } = {},
): EditorIssue[] {
	const out: EditorIssue[] = [];
	if (opts.active && draft.gallery.length === 0) {
		out.push(issue("galleryRequiredForActive", "gallery"));
	}
	const title = draft.title.trim();
	if (title === "") out.push(issue("titleRequired", "title"));
	if (runes(title) > LIMITS.titleRunes) {
		out.push(issue("titleMax", "title", { max: LIMITS.titleRunes }));
	}
	if (draft.categoryId === "")
		out.push(issue("categoryRequired", "category_id"));
	if (parseHashtags(draft.hashtags).length > LIMITS.hashtags) {
		out.push(issue("hashtagsMax", "hashtag_inputs", { max: LIMITS.hashtags }));
	}
	if (draft.gallery.length > LIMITS.galleryItems) {
		out.push(issue("galleryMax", "gallery", { max: LIMITS.galleryItems }));
	}
	if (draft.axes.length > LIMITS.axes) {
		out.push(issue("axesMax", "axes", { max: LIMITS.axes }));
	}
	out.push(...validateDescription(draft.description));
	out.push(...validateAxes(draft.axes));
	out.push(...validateSkus(draft));
	const low = draft.lowStockThreshold.trim();
	if (
		low !== "" &&
		(!DIGITS.test(low) || Number(low) > LOW_STOCK_THRESHOLD_MAX)
	) {
		out.push(
			issue("lowStockInvalid", "low_stock_threshold", {
				max: LOW_STOCK_THRESHOLD_MAX,
			}),
		);
	}
	return out;
}
