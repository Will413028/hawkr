import type { Metadata } from "next";
import NotFoundView from "@/components/shared/NotFoundView";
import RootDocument, { rootViewport } from "@/components/shared/RootDocument";
import { defaultLocale } from "@/lib/intl/locales";
import { buildRootMetadata, SITE_NAME } from "@/lib/seo/metadata";

export const metadata: Metadata = {
	...buildRootMetadata(defaultLocale, { shareImage: false }),
	title: `找不到頁面 | ${SITE_NAME}`,
};

export const viewport = rootViewport;

export default function GlobalNotFound() {
	return (
		<RootDocument locale={defaultLocale}>
			<NotFoundView />
		</RootDocument>
	);
}
