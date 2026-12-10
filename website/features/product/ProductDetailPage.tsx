import { Suspense } from "react";
import ProductUnavailableView from "@/features/product/ProductUnavailableView";
import { getCachedCategoryTree, getCachedProduct } from "@/lib/api/cached";
import { prerenderSafe } from "@/lib/api/prerender";
import type { AppLocale } from "@/lib/intl/locales";
import ProductReviewsSkeleton from "./components/ProductReviewsSkeleton";
import ProductSellerIntro from "./components/ProductSellerIntro";
import { isProductId, productDetailView } from "./detailView";
import ProductDetailLayout, {
	productSellerRecord,
} from "./ProductDetailLayout";
import ReviewsAsync from "./ReviewsAsync";
import SellerIntroAsync from "./SellerIntroAsync";

interface Props {
	productId: string;
	locale: AppLocale;
}

export default async function ProductDetailPage({
	productId: id,
	locale,
}: Props) {
	if (!isProductId(id)) return <ProductUnavailableView productId={id} />;
	const [product, categories] = await Promise.all([
		getCachedProduct(id, locale).catch(prerenderSafe(null)),
		getCachedCategoryTree(locale).catch(prerenderSafe([])),
	]);

	if (!product) {
		return <ProductUnavailableView productId={id} />;
	}

	const view = productDetailView(product, categories);
	const sellerStoreId = view.store?.id ?? "";
	const productSeller = productSellerRecord(view);
	const sellerIntroSlot = sellerStoreId ? (
		<Suspense
			key="seller-intro"
			fallback={
				<ProductSellerIntro
					sellerId={sellerStoreId}
					productSeller={productSeller}
					pending
				/>
			}
		>
			<SellerIntroAsync
				sellerId={sellerStoreId}
				productSeller={productSeller}
			/>
		</Suspense>
	) : undefined;
	const reviewsSlot = (
		<Suspense key="reviews" fallback={<ProductReviewsSkeleton />}>
			<ReviewsAsync productId={id} />
		</Suspense>
	);

	return (
		<ProductDetailLayout
			view={view}
			productId={id}
			reviews={[]}
			reviewTotal={view.reviewCount}
			sellerIntroSlot={sellerIntroSlot}
			reviewsSlot={reviewsSlot}
		/>
	);
}
