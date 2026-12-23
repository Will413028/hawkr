import type { Metadata } from "next";
import HomePage from "@/features/home/HomePage";
import { messagesFor } from "@/lib/intl/config";
import {
	buildPageMetadata,
	defaultTitleFor,
	localeFromParam,
} from "@/lib/seo/metadata";

export const unstable_dynamicStaleTime = 300;

export async function generateMetadata({
	params,
}: {
	params: Promise<{ locale: string }>;
}): Promise<Metadata> {
	const locale = localeFromParam((await params).locale);
	return buildPageMetadata({
		title: { absolute: defaultTitleFor(locale) },
		description: messagesFor(locale).content.meta.homeDescription,
		path: "/",
		locale,
	});
}

export default async function Page({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const locale = localeFromParam((await params).locale);
	return <HomePage locale={locale} />;
}
