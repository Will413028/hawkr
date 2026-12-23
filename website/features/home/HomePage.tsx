import { Suspense } from "react";
import { HomeSkeleton } from "@/components/shared/RouteLoadingVariants";
import HomeBlocks from "@/features/home/components/HomeBlocks";
import HomeCategorySection from "@/features/home/components/HomeCategorySection";
import HomeMemberMobileSearch from "@/features/home/components/HomeMemberMobileSearch";
import HomeSectionErrorBoundary from "@/features/home/components/HomeSectionErrorBoundary";
import { openhuninn } from "@/lib/fonts/openhuninn";
import { zenMaruGothic } from "@/lib/fonts/zenMaruGothic";
import type { AppLocale } from "@/lib/intl/locales";
import { defaultTitleFor } from "@/lib/seo/metadata";
import "@/styles/features/market.css";
import "@/styles/features/feed-components.css";
import "@/styles/features/home.css";

export default function HomePage({ locale }: { locale: AppLocale }) {
	return (
		<div
			className={`hkh-page home-page ${zenMaruGothic.variable} ${openhuninn.variable}`}
		>
			<h1 className="sr-only">{defaultTitleFor(locale)}</h1>

			<HomeMemberMobileSearch />
			<HomeSectionErrorBoundary>
				<Suspense fallback={<HomeSkeleton />}>
					<HomeCategorySection locale={locale} />
				</Suspense>
			</HomeSectionErrorBoundary>
			<HomeSectionErrorBoundary terminalOnError>
				<Suspense fallback={<HomeSkeleton />}>
					<HomeBlocks locale={locale} />
				</Suspense>
			</HomeSectionErrorBoundary>
		</div>
	);
}
