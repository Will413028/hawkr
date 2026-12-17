import type { ProductDescriptionBlock } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import type { Image as ApiImage } from "@hawkr/api/gen/hawkr/common/v1alpha1/image_pb";
import { StoreCardStatus } from "@hawkr/api/gen/hawkr/common/v1alpha1/store_card_pb";
import { townByCode } from "@hawkr/twaddr/lookup";
import type {
	CatalogCategory,
	Product,
	ProductAvailability,
} from "@/lib/catalog/public";
import { minorNumber } from "@/lib/money/minor-units";

export interface DetailSku {
	id: string;
	name: string;
	price: number;
	listPrice?: number;
	stock?: number;
	availability: ProductAvailability;
}

export interface DetailStore {
	id: string;
	storeCode: string;
	name: string;
	logo?: ApiImage;
	location: string;
}

export interface DetailCategory {
	id: string;
	name: string;
}

export interface ProductDetailView {
	title: string;
	categoryTrail: DetailCategory[];
	images: ApiImage[];
	tags: string[];
	store?: DetailStore;
	ratingAverage?: number;
	reviewCount: number;
	skus: DetailSku[];
	description: ProductDescriptionBlock[];
}

const PRODUCT_ID =
	/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

export function isProductId(id: string): boolean {
	return PRODUCT_ID.test(id);
}

export function storeLocation(area: {
	regionCode: string;
	locality: string;
}): string {
	if (area.regionCode !== "TW") return "";
	const town = townByCode(area.locality);
	return town ? `${town.countyName}${town.name}` : "";
}

export function categoryTrail(
	tree: readonly CatalogCategory[],
	id: string,
): DetailCategory[] {
	for (const node of tree) {
		if (node.id === id) return [{ id: node.id, name: node.name }];
		const rest = categoryTrail(node.children, id);
		if (rest.length > 0) return [{ id: node.id, name: node.name }, ...rest];
	}
	return [];
}

export function productDetailView(
	product: Product,
	categories: readonly CatalogCategory[],
): ProductDetailView {
	const store = product.store;
	return {
		title: product.title,
		categoryTrail: categoryTrail(categories, product.categoryId),
		images: product.gallery.flatMap((g) => (g.image ? [g.image] : [])),
		tags: product.hashtags.map((h) => h.display),
		...(store && store.status === StoreCardStatus.OPEN
			? {
					store: {
						id: store.id,
						storeCode: store.storeCode,
						name: store.name?.trim() ?? "",
						...(store.logo ? { logo: store.logo } : {}),
						location: storeLocation(store),
					},
				}
			: {}),
		...(product.ratingAverage !== undefined
			? { ratingAverage: product.ratingAverage }
			: {}),
		reviewCount: product.reviewCount,
		skus: product.skus.map((s) => {
			const price = minorNumber(s.price);
			const compareAt =
				s.compareAtPrice !== undefined ? minorNumber(s.compareAtPrice) : 0;
			return {
				id: s.id,
				name: [s.option1, s.option2].filter(Boolean).join(" / "),
				price,
				...(compareAt > price ? { listPrice: compareAt } : {}),
				stock: s.stockQty,
				availability: s.availability,
			};
		}),
		description: product.description,
	};
}
