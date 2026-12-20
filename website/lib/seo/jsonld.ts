import { ProductAvailability } from "@hawkr/api/gen/hawkr/catalog/v1alpha1/catalog_pb";
import type {
	BreadcrumbList,
	FAQPage,
	ItemAvailability,
	ItemList,
	Organization,
	Product,
	ProfilePage,
	SearchAction,
	WebSite,
	WithContext,
} from "schema-dts";
import type { AppLocale } from "@/lib/intl/locales";
import { siteNameFor } from "./metadata";
import { absoluteUrl, siteUrl } from "./urls";

export function organizationSchema(
	locale: AppLocale,
): WithContext<Organization> {
	return {
		"@context": "https://schema.org",
		"@type": "Organization",
		name: siteNameFor(locale),
		url: siteUrl(),
		logo: `${siteUrl()}/brand/app-icon.svg`,
	};
}

export function webSiteSchema(locale: AppLocale): WithContext<WebSite> {
	const searchAction = {
		"@type": "SearchAction" as const,
		target: {
			"@type": "EntryPoint" as const,
			urlTemplate: `${absoluteUrl("/search", locale)}?q={search_term_string}`,
		},
		"query-input": "required name=search_term_string",
	} as unknown as SearchAction;
	return {
		"@context": "https://schema.org",
		"@type": "WebSite",
		name: siteNameFor(locale),
		url: absoluteUrl("/", locale),
		inLanguage: locale,
		potentialAction: searchAction,
	};
}

export interface ProductSchemaInput {
	name: string;

	url: string;
	description?: string;

	image?: string;

	price?: number;

	priceRange?: { low: number; high: number };

	priceCurrency?: string;

	availability?: SchemaAvailability;

	purchasable?: boolean;

	rating?: { value: number; count: number };
}

export type SchemaAvailability = "InStock" | "OutOfStock" | "Discontinued";

export function schemaAvailability(
	availability: ProductAvailability,
): SchemaAvailability {
	switch (availability) {
		case ProductAvailability.IN_STOCK:
			return "InStock";
		case ProductAvailability.OUT_OF_STOCK:
			return "OutOfStock";
		default:
			return "Discontinued";
	}
}

export function productSchema(input: ProductSchemaInput): WithContext<Product> {
	const effectiveAvailability =
		input.purchasable === false ? "OutOfStock" : input.availability;
	const availability =
		effectiveAvailability === undefined
			? undefined
			: (`https://schema.org/${effectiveAvailability}` as ItemAvailability);

	let offers:
		| {
				"@type": "AggregateOffer";
				lowPrice: number;
				highPrice: number;
				priceCurrency: string;
				availability?: ItemAvailability;
				url: string;
		  }
		| {
				"@type": "Offer";
				price: number;
				priceCurrency: string;
				availability?: ItemAvailability;
				url: string;
		  }
		| undefined;
	const availabilityField = availability === undefined ? {} : { availability };
	const priceCurrency = input.priceCurrency;
	if (priceCurrency !== undefined && input.priceRange) {
		offers = {
			"@type": "AggregateOffer" as const,
			lowPrice: input.priceRange.low,
			highPrice: input.priceRange.high,
			priceCurrency,
			...availabilityField,
			url: input.url,
		};
	} else if (priceCurrency !== undefined && typeof input.price === "number") {
		offers = {
			"@type": "Offer" as const,
			price: input.price,
			priceCurrency,
			...availabilityField,
			url: input.url,
		};
	}

	const schema: WithContext<Product> = {
		"@context": "https://schema.org",
		"@type": "Product",
		name: input.name,
		url: input.url,
	};
	if (offers !== undefined) schema.offers = offers;
	if (input.description) schema.description = input.description;
	if (input.image) schema.image = input.image;
	if (input.rating && input.rating.count > 0) {
		schema.aggregateRating = {
			"@type": "AggregateRating",
			ratingValue: input.rating.value,
			reviewCount: input.rating.count,
		};
	}
	return schema;
}

export function breadcrumbSchema(
	crumbs: Array<{ name: string; url: string }>,
): WithContext<BreadcrumbList> {
	return {
		"@context": "https://schema.org",
		"@type": "BreadcrumbList",
		itemListElement: crumbs.map((c, i) => ({
			"@type": "ListItem",
			position: i + 1,
			name: c.name,
			item: c.url,
		})),
	};
}

export interface SellerSchemaInput {
	name: string;
	url: string;
	description?: string;
	image?: string;
}

export function sellerSchema(
	input: SellerSchemaInput,
): WithContext<ProfilePage> {
	const org: {
		"@type": "Organization";
		name: string;
		url: string;
		description?: string;
		image?: string;
	} = { "@type": "Organization", name: input.name, url: input.url };
	if (input.description) org.description = input.description;
	if (input.image) org.image = input.image;
	return {
		"@context": "https://schema.org",
		"@type": "ProfilePage",
		mainEntity: org,
	};
}

export function faqSchema(
	items: Array<{ q: string; a: string }>,
	locale: AppLocale,
): WithContext<FAQPage> {
	return {
		"@context": "https://schema.org",
		"@type": "FAQPage",
		inLanguage: locale,
		mainEntity: items.map((it) => ({
			"@type": "Question",
			name: it.q,
			acceptedAnswer: { "@type": "Answer", text: it.a },
		})),
	};
}

export function itemListSchema(urls: string[]): WithContext<ItemList> {
	return {
		"@context": "https://schema.org",
		"@type": "ItemList",
		itemListElement: urls.map((url, i) => ({
			"@type": "ListItem",
			position: i + 1,
			url,
		})),
	};
}
