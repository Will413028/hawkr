import type { Metadata } from "next";
import { createTranslator } from "next-intl";
import JsonLd from "@/components/seo/JsonLd";
import { publicSellerPricingFaqs } from "@/features/seller/pricing/public-data";
import SellerPricingPage from "@/features/seller/pricing/SellerPricingPage";
import { messagesFor } from "@/lib/intl/config";
import { breadcrumbSchema, faqSchema } from "@/lib/seo/jsonld";
import { buildPageMetadata, localeFromParam } from "@/lib/seo/metadata";
import { absoluteUrl } from "@/lib/seo/urls";

export async function generateMetadata({
	params,
}: {
	params: Promise<{ locale: string }>;
}): Promise<Metadata> {
	const locale = localeFromParam((await params).locale);
	const meta = messagesFor(locale).content.meta;
	return buildPageMetadata({
		title: { absolute: meta.pricingTitle },
		description: meta.pricingDescription,
		path: "/seller/pricing",
		locale,
	});
}

export default async function Page({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const locale = localeFromParam((await params).locale);
	const storefrontText = createTranslator({
		locale,
		messages: messagesFor(locale),
		namespace: "content.storefront",
	});
	return (
		<>
			<JsonLd
				data={breadcrumbSchema([
					{ name: "首頁", url: absoluteUrl("/", locale) },
					{ name: "賣家招募", url: absoluteUrl("/seller", locale) },
					{ name: "合作方案", url: absoluteUrl("/seller/pricing", locale) },
				])}
			/>
			<JsonLd
				data={faqSchema(
					publicSellerPricingFaqs(storefrontText).map((faq) => ({
						q: faq.question,
						a: faq.answer,
					})),
					locale,
				)}
			/>
			<SellerPricingPage />
		</>
	);
}
