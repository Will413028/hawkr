import type { Metadata } from "next";
import AboutPage from "@/features/about/AboutPage";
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
		title: { absolute: meta.aboutTitle },
		description: meta.aboutDescription,
		path: "/about",
		locale,
	});
}

export default async function Page({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const locale = localeFromParam((await params).locale);
	return <AboutPage locale={locale} />;
}
