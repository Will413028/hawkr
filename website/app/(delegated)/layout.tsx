import RootDocument, { rootViewport } from "@/components/shared/RootDocument";
import { defaultLocale } from "@/lib/intl/locales";
import { buildRootMetadata } from "@/lib/seo/metadata";

export const metadata = buildRootMetadata(defaultLocale);

export const viewport = rootViewport;

export default function DelegatedRootLayout({
	children,
}: {
	children: React.ReactNode;
}) {
	return <RootDocument locale={defaultLocale}>{children}</RootDocument>;
}
