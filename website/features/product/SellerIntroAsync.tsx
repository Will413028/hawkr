import { unstable_rethrow } from "next/navigation";
import { getCachedStoreOrThrow } from "@/lib/api/cached";
import ProductSellerIntro from "./components/ProductSellerIntro";

function withoutStoreCode(productSeller: unknown): unknown {
	if (!productSeller || typeof productSeller !== "object") return productSeller;
	const { storeCode: _storeCode, ...rest } = productSeller as Record<
		string,
		unknown
	>;
	return rest;
}

export default async function SellerIntroAsync({
	sellerId,
	productSeller,
}: {
	sellerId: string;
	productSeller: unknown;
}) {
	const storeCode = String(
		(productSeller as { storeCode?: unknown } | null)?.storeCode ?? "",
	).trim();
	if (storeCode) {
		let store: Awaited<ReturnType<typeof getCachedStoreOrThrow>> = null;
		let readFailed = false;
		try {
			store = await getCachedStoreOrThrow(storeCode);
		} catch (error) {
			unstable_rethrow(error);
			readFailed = true;
			if (process.env.NEXT_PHASE !== "phase-production-build") {
				console.warn("[SellerIntroAsync] store read failed", error);
			}
		}
		const absent = !readFailed && store === null;
		return (
			<ProductSellerIntro
				sellerId={sellerId}
				seller={store ? { ...store, logoUrl: store.logo_url } : null}
				sellerStats={
					store?.ratingAverage !== undefined && store.reviewCount !== undefined
						? { avgRating: store.ratingAverage, totalCount: store.reviewCount }
						: null
				}
				followerStats={
					store?.followerCount !== undefined
						? { followers: store.followerCount }
						: null
				}
				productSeller={absent ? withoutStoreCode(productSeller) : productSeller}
			/>
		);
	}
	return (
		<ProductSellerIntro
			sellerId={sellerId}
			seller={null}
			sellerStats={null}
			followerStats={null}
			productSeller={productSeller}
		/>
	);
}
