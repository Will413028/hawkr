import type { Metadata } from "next";
import { Suspense } from "react";
import FeedPage from "@/features/feed/FeedPage";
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
		title: { absolute: meta.feedTitle },
		description: meta.feedDescription,
		path: "/feed",
		locale,
	});
}

export default function Page() {
	return (
		<>
			<h1 className="sr-only">Hawkr 動態</h1>
			<Suspense fallback={null}>
				<FeedPage />
			</Suspense>
		</>
	);
}
