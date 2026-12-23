import type { Metadata } from "next";
import SellerLandingPage from "@/features/seller/landing/SellerLandingPage";
import { messagesFor } from "@/lib/intl/config";
import { buildPageMetadata, localeFromParam } from "@/lib/seo/metadata";

export async function generateMetadata({
	params,
}: {
	params: Promise<{ locale: string }>;
}): Promise<Metadata> {
	const locale = localeFromParam((await params).locale);
	const meta = messagesFor(locale).content.meta;
	return buildPageMetadata({
		title: { absolute: meta.sellerTitle },
		description: meta.sellerDescription,
		path: "/seller",
		locale,
	});
}

export default async function Page({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const locale = localeFromParam((await params).locale);
	return <SellerLandingPage locale={locale} />;
}
