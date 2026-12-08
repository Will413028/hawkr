import { create } from "@bufbuild/protobuf";
import {
	type ProductDescriptionBlock,
	ProductDescriptionBlockSchema,
} from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import {
	type Image as ApiImage,
	ImageSchema,
} from "@hawkr/api/gen/hawkr/common/v1alpha1/image_pb";
import { ProductAvailability } from "@/lib/catalog/public";
import { formatTaipeiDate } from "@/lib/date/taipei";
import { buildImageUrl, type ImagePreset } from "@/lib/media/cdn";
import { parseRating, parseReviewCount } from "@/lib/products/rating";
import type { Review } from "@/lib/reviews/repo";
import type { DetailSku, ProductDetailView } from "./detailView";
import type { ProductReview } from "./ProductDetailLayout";

export type { ProductReview };

export interface DeriveInput {
	product: Record<string, unknown>;
	seller: unknown;
	sellerStats: unknown;
	reviewsResult: { reviews: Review[]; total: number } | null;
}

export interface DerivedLayoutProps {
	view: ProductDetailView;
	seller: unknown;
	sellerStats: unknown;
	reviews: ProductReview[];
	reviewTotal: number;
	sellerStoreId: string;
}

export function textOrEmpty(value: unknown): string {
	return typeof value === "string" ? value.trim() : "";
}

export function textOrNumber(value: unknown): string {
	if (typeof value === "string") return value.trim();
	if (typeof value === "number" && Number.isFinite(value)) return String(value);
	return "";
}

export function asRecord(value: unknown): Record<string, unknown> {
	return value && typeof value === "object"
		? (value as Record<string, unknown>)
		: {};
}

export function getProductSellerStoreId(product: unknown): string {
	const productRecord = asRecord(product);
	const sellerRecord = asRecord(productRecord.seller);
	return textOrEmpty(
		sellerRecord.storeId ||
			productRecord.sellerAccountId ||
			productRecord.storeId ||
			productRecord.createdBy,
	);
}

function legacyImage(key: string): ApiImage {
	return create(ImageSchema, {
		uriTemplate: buildImageUrl(key, "{preset}" as ImagePreset),
	});
}

function categoryTrail(product: Record<string, unknown>) {
	const trail = [
		textOrEmpty(product.categoryLv1Name),
		textOrEmpty(product.categoryLv2Name),
		textOrEmpty(product.categoryLv3Name),
	].filter(Boolean);
	const names =
		trail.length > 0
			? trail
			: [textOrEmpty(product.categoryName)].filter(Boolean);
	return names.map((name) => ({ id: name, name }));
}

function galleryKeys(product: Record<string, unknown>): string[] {
	const keys = Array.isArray(product.imageKeys)
		? (product.imageKeys as unknown[]).map(textOrEmpty).filter(Boolean)
		: [];
	if (keys.length > 0) return keys;
	const single = textOrEmpty(product.imageKey);
	if (single) return [single];
	return Array.isArray(product.gallery)
		? (product.gallery as unknown[])
				.map((g) => textOrEmpty(asRecord(g).imageKey))
				.filter(Boolean)
		: [];
}

function galleryTags(product: Record<string, unknown>): string[] {
	for (const raw of [product.hashtags, product.tags]) {
		if (!Array.isArray(raw)) continue;
		const tags = raw
			.map((t) =>
				typeof t === "string"
					? t.trim()
					: textOrEmpty(
							asRecord(t).name ??
								asRecord(t).label ??
								asRecord(t).tag ??
								asRecord(t).value,
						),
			)
			.filter(Boolean);
		if (tags.length > 0) return tags;
	}
	return [];
}

function positive(value: unknown): number {
	if (value == null || value === "") return 0;
	const n = typeof value === "number" ? value : Number(value);
	return Number.isFinite(n) && n > 0 ? n : 0;
}

function legacySkus(product: Record<string, unknown>): DetailSku[] {
	const raw = Array.isArray(product.skus) ? (product.skus as unknown[]) : [];
	const purchasable = product.purchasable !== false;
	return raw.map((item, i) => {
		const s = asRecord(item);
		const regular = positive(s.price);
		const sale = positive(s.salePrice);
		const original = positive(s.listPrice ?? s.originalPrice);
		const onSale = sale > 0 && sale < regular;
		const price = onSale ? sale : regular;
		const list = onSale
			? Math.max(regular, original)
			: original > regular
				? original
				: 0;
		const stock = Number.parseInt(textOrEmpty(textOrNumber(s.stockQty)), 10);
		const known = Number.isFinite(stock) && stock >= 0;
		const name = textOrEmpty(s.skuName);
		return {
			id: textOrNumber(s.id) || String(i),
			name: name || (raw.length === 1 ? "預設" : `規格 ${i + 1}`),
			price,
			...(list > price ? { listPrice: list } : {}),
			...(known ? { stock } : {}),
			availability: !purchasable
				? ProductAvailability.DISCONTINUED
				: known && stock <= 0
					? ProductAvailability.OUT_OF_STOCK
					: ProductAvailability.IN_STOCK,
		};
	});
}

function runsText(runs: unknown): string {
	return Array.isArray(runs)
		? runs.map((r) => textOrEmpty(asRecord(r).text)).join("")
		: "";
}

function parsed(json: unknown): Record<string, unknown> {
	if (typeof json !== "string") return {};
	try {
		return asRecord(JSON.parse(json));
	} catch {
		return {};
	}
}

function legacyBlock(
	block: Record<string, unknown>,
): ProductDescriptionBlock | null {
	switch (block.type) {
		case "text": {
			const text = runsText(block.runs) || textOrEmpty(block.content);
			return text
				? create(ProductDescriptionBlockSchema, {
						block: { case: "paragraph", value: text },
					})
				: null;
		}
		case "image": {
			const key = textOrEmpty(block.imageUrl) || textOrEmpty(block.imageKey);
			return key
				? create(ProductDescriptionBlockSchema, {
						block: {
							case: "image",
							value: { image: legacyImage(key), alt: textOrEmpty(block.alt) },
						},
					})
				: null;
		}
		case "list": {
			const items = Array.isArray(parsed(block.listJson).items)
				? (parsed(block.listJson).items as unknown[])
						.map((item) => runsText(asRecord(item).runs))
						.filter(Boolean)
				: [];
			return items.length > 0
				? create(ProductDescriptionBlockSchema, {
						block: { case: "bulletList", value: { items } },
					})
				: null;
		}
		case "table": {
			const rows = Array.isArray(parsed(block.tableJson).rows)
				? (parsed(block.tableJson).rows as unknown[]).map((row) => ({
						cells: Array.isArray(row)
							? row.map((cell) => runsText(asRecord(cell).runs))
							: [],
					}))
				: [];
			return rows.length > 0
				? create(ProductDescriptionBlockSchema, {
						block: { case: "table", value: { rows } },
					})
				: null;
		}
		default:
			return null;
	}
}

function legacyDescription(
	product: Record<string, unknown>,
): ProductDescriptionBlock[] {
	const blocks = asRecord(product.description).blocks;
	return Array.isArray(blocks)
		? blocks.flatMap((b) => {
				const out = legacyBlock(asRecord(b));
				return out ? [out] : [];
			})
		: [];
}

export function mapLiveReviews(
	reviewsResult: { reviews: Review[]; total: number } | null,
): { reviews: ProductReview[]; total: number } {
	const total = reviewsResult?.total ?? 0;
	const reviews: ProductReview[] = (reviewsResult?.reviews ?? []).map((rv) => ({
		id: rv.id,
		author: rv.username,
		isMine: rv.isMine,
		avatar: rv.avatarUrl ?? "",
		rating: rv.rating,
		text: rv.content,
		photos: rv.imageUrls,
		created_at: rv.createdAt,
		date: formatTaipeiDate(rv.createdAt),
	}));
	return { reviews, total };
}

export function deriveDetailLayoutProps(
	input: DeriveInput,
): DerivedLayoutProps {
	const { product, seller, sellerStats, reviewsResult } = input;
	const sellerStoreId = getProductSellerStoreId(product);
	const productSeller = asRecord(product.seller);
	const rating = parseRating(product.rating);

	const { reviews: liveReviews, total: liveReviewTotal } =
		mapLiveReviews(reviewsResult);
	const productReviews: ProductReview[] = Array.isArray(product.reviews)
		? (product.reviews as unknown[]).map((r) => asRecord(r) as ProductReview)
		: [];
	const reviews = liveReviews.length > 0 ? liveReviews : productReviews;
	const reviewTotal = Object.hasOwn(product, "reviewCount")
		? parseReviewCount(product.reviewCount)
		: liveReviewTotal > 0
			? liveReviewTotal
			: reviews.length;

	const logo = textOrEmpty(productSeller.logoUrl);
	const view: ProductDetailView = {
		title: textOrEmpty(product.name),
		categoryTrail: categoryTrail(product),
		images: galleryKeys(product).map(legacyImage),
		tags: galleryTags(product),
		...(sellerStoreId
			? {
					store: {
						id: sellerStoreId,
						storeCode: textOrEmpty(productSeller.storeCode),
						name: textOrEmpty(productSeller.name),
						...(logo ? { logo: legacyImage(logo) } : {}),
						location: textOrEmpty(productSeller.address),
					},
				}
			: {}),
		...(rating != null ? { ratingAverage: rating } : {}),
		reviewCount: reviewTotal,
		skus: legacySkus(product),
		description: legacyDescription(product),
	};

	return { view, seller, sellerStats, reviews, reviewTotal, sellerStoreId };
}
