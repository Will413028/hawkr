import type { Metadata } from "next";
import { MarketProductsListPage } from "@/features/market/products";
import { messagesFor } from "@/lib/intl/config";
import { buildPageMetadata, localeFromParam } from "@/lib/seo/metadata";

export const unstable_dynamicStaleTime = 300;

export async function generateMetadata({
	params,
}: {
	params: Promise<{ locale: string }>;
}): Promise<Metadata> {
	const locale = localeFromParam((await params).locale);
	const meta = messagesFor(locale).content.meta;
	return buildPageMetadata({
		title: { absolute: meta.marketTitle },
		description: meta.marketDescription,
		path: "/market/products",
		locale,
	});
}

export default async function Page({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const locale = localeFromParam((await params).locale);
	return (
		<>
			<h1 className="sr-only">
				{messagesFor(locale).content.meta.marketHeading}
			</h1>
			<MarketProductsListPage locale={locale} />
		</>
	);
}
