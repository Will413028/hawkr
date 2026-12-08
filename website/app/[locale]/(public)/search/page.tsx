import type { Metadata } from "next";
import { Suspense } from "react";
import SearchPage from "@/features/search/SearchPage";
import { localeFromParam, noindexMetadata } from "@/lib/seo/metadata";

export const unstable_dynamicStaleTime = 300;

export const metadata: Metadata = {
	...noindexMetadata(),
	title: "搜尋",
};

export default async function Page({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const { locale } = await params;
	return (
		<Suspense fallback={null}>
			<SearchPage locale={localeFromParam(locale)} />
		</Suspense>
	);
}
