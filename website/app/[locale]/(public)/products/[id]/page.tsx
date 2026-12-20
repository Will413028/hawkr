import type { Metadata } from "next";
import { notFound } from "next/navigation";
import ViewItemTracker from "@/components/analytics/ViewItemTracker";
import JsonLd from "@/components/seo/JsonLd";
import { ProductDetailPage } from "@/features/product";
import { isProductId, productDetailView } from "@/features/product/detailView";
import type { GA4Item } from "@/lib/analytics/types";
import { getCachedCategoryTree, getCachedProduct } from "@/lib/api/cached";
import { prerenderSafe } from "@/lib/api/prerender";
import { SENTINEL_PRODUCT_ID } from "@/lib/api/static-params";
import type { AppLocale } from "@/lib/intl/locales";
import { imageUri } from "@/lib/media/image";
import { currencyCodeOf, minorNumber } from "@/lib/money/minor-units";
import {
	breadcrumbSchema,
	productSchema,
	schemaAvailability,
} from "@/lib/seo/jsonld";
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

export function generateStaticParams() {
	return [{ id: SENTINEL_PRODUCT_ID }];
}

function assertValidId(id: string) {
	if (!isProductId(id)) notFound();
}

async function readProduct(id: string, locale: AppLocale) {
	const [product, categories] = await Promise.all([
		getCachedProduct(id, locale).catch(prerenderSafe(null)),
		getCachedCategoryTree(locale).catch(prerenderSafe([])),
	]);
	return product
		? { product, view: productDetailView(product, categories) }
		: null;
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
	const { id, locale } = await params;
	assertValidId(id);
	const pageLocale = localeFromParam(locale);
	const read = await readProduct(id, pageLocale);
	if (!read) return { title: "找不到商品" };
	const { view } = read;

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
	const read = await readProduct(id, locale);
	if (!read) notFound();
	const { product, view } = read;
	const canonical = productUrl(id, locale);

	const currency = currencyCodeOf(product.minPrice);
	const low = minorNumber(product.minPrice);
	const high = minorNumber(product.maxPrice);
	const availability = schemaAvailability(product.availability);
	const rating = product.ratingAverage;

	const jsonLd = (
		<JsonLd
			data={[
				productSchema({
					name: view.title,
					url: canonical,
					image: imageUri(view.images[0], "detail") ?? "",
					description: productSeoDescription(view),
					priceCurrency: currency,
					...(high > low && low > 0
						? { priceRange: { low, high } }
						: low > 0
							? { price: low }
							: {}),
					availability,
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
			<ViewItemTracker item={viewItem} currency={currency} />
			<ProductDetailPage productId={id} locale={locale} />
		</>
	);
}
