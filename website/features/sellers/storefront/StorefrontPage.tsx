import SellerProductsClient from "@/features/sellers/storefront/SellerProductsClient";
import { getCachedStoreProducts } from "@/lib/api/cached";
import { prerenderSafe } from "@/lib/api/prerender";
import type { AppLocale } from "@/lib/intl/locales";

export const STOREFRONT_PAGE_SIZE = 12;

interface Props {
	sellerId: string;
	locale: AppLocale;
}

export default async function StorefrontPage({ sellerId, locale }: Props) {
	const first = await getCachedStoreProducts(
		sellerId,
		STOREFRONT_PAGE_SIZE,
		locale,
	).catch(prerenderSafe(null));

	return (
		<SellerProductsClient
			key={sellerId}
			sellerId={sellerId}
			initial={first ?? { items: [], nextPageToken: "" }}
			unavailable={first === null}
		/>
	);
}
