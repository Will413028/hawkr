import type { Metadata } from "next";
import { notFound } from "next/navigation";
import RootDocument, { rootViewport } from "@/components/shared/RootDocument";
import {
	allRoutableLocales,
	defaultLocale,
	resolveRoutableLocale,
} from "@/lib/intl/locales";
import { buildRootMetadata } from "@/lib/seo/metadata";

type LocaleParams = { params: Promise<{ locale: string }> };

export function generateStaticParams() {
	return allRoutableLocales().map((locale) => ({ locale }));
}

export async function generateMetadata({
	params,
}: LocaleParams): Promise<Metadata> {
	const locale = resolveRoutableLocale((await params).locale) ?? defaultLocale;
	return buildRootMetadata(locale);
}

export const viewport = rootViewport;

export default async function LocaleLayout({
	children,
	params,
}: LocaleParams & { children: React.ReactNode }) {
	const locale = resolveRoutableLocale((await params).locale);
	if (!locale) notFound();
	return <RootDocument locale={locale}>{children}</RootDocument>;
}
