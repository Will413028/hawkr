import type { Metadata } from "next";
import { notFound } from "next/navigation";
import ViewItemTracker from "@/components/analytics/ViewItemTracker";
import JsonLd from "@/components/seo/JsonLd";
import { ProductDetailPage } from "@/features/product";
import { productDetailView } from "@/features/product/detailView";
import type { GA4Item } from "@/lib/analytics/types";
import { getCachedCategoryTree, getCachedProduct } from "@/lib/api/cached";
import { prerenderSafe } from "@/lib/api/prerender";
import { SENTINEL_PRODUCT_ID } from "@/lib/api/static-params";
import { ProductAvailability } from "@/lib/catalog/public";
import { imageUri } from "@/lib/media/image";
import { breadcrumbSchema, productSchema } from "@/lib/seo/jsonld";
import {
	localeFromParam,
	productSeoTitle,
	socialImages,
} from "@/lib/seo/metadata";
import { productSeoDescription } from "@/lib/seo/product-summary";
import { absoluteUrl, productUrl } from "@/lib/seo/urls";

interface Props {
	params: Promise<{ locale: string; id: string }>;
}

const PRODUCT_ID =
	/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

export function generateStaticParams() {
	return [{ id: SENTINEL_PRODUCT_ID }];
}

function assertValidId(id: string) {
	if (!PRODUCT_ID.test(id)) notFound();
}

async function readProduct(id: string) {
	const [product, categories] = await Promise.all([
		getCachedProduct(id).catch(prerenderSafe(null)),
		getCachedCategoryTree().catch(prerenderSafe([])),
	]);
	return product
		? { product, view: productDetailView(product, categories) }
		: null;
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
	const { id, locale } = await params;
	assertValidId(id);
	const read = await readProduct(id);
	if (!read) return { title: "找不到商品" };
	const { view } = read;

	const pageLocale = localeFromParam(locale);
	const title = productSeoTitle(
		{ name: view.title, sellerName: view.store?.name },
		pageLocale,
	);
	const description = productSeoDescription(view);
	const canonical = productUrl(id, pageLocale);

	return {
		title: { absolute: title },
		description,
		alternates: { canonical },
		openGraph: {
			title,
			description,
			url: canonical,
			images: socialImages(imageUri(view.images[0], "detail") ?? ""),
			type: "website",
		},
	};
}

export default async function Page({ params }: Props) {
	const { id, locale: rawLocale } = await params;
	assertValidId(id);
	const locale = localeFromParam(rawLocale);
	const read = await readProduct(id);
	if (!read) notFound();
	const { product, view } = read;
	const canonical = productUrl(id, locale);

	const low = Number(product.minPrice);
	const high = Number(product.maxPrice);
	const available = product.availability === ProductAvailability.AVAILABLE;
	const rating = product.ratingAverage;

	const jsonLd = (
		<JsonLd
			data={[
				productSchema({
					name: view.title,
					url: canonical,
					image: imageUri(view.images[0], "detail") ?? "",
					description: productSeoDescription(view),
					...(high > low && low > 0
						? { priceRange: { low, high } }
						: low > 0
							? { price: low }
							: {}),
					availability: available ? "InStock" : "OutOfStock",
					...(rating !== undefined && product.reviewCount > 0
						? { rating: { value: rating, count: product.reviewCount } }
						: {}),
				}),
				breadcrumbSchema([
					{
						name: "Hawkr 市集",
						url: absoluteUrl("/market/products", locale),
					},
					{ name: view.title, url: canonical },
				]),
			]}
		/>
	);

	const viewItem: GA4Item = {
		item_id: id,
		item_name: view.title,
		...(low > 0 ? { price: low } : {}),
		...(view.store?.name ? { item_brand: view.store.name } : {}),
	};

	return (
		<>
			{jsonLd}
			<ViewItemTracker item={viewItem} />
			<ProductDetailPage productId={id} />
		</>
	);
}
