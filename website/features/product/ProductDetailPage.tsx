import { Suspense } from "react";
import ProductUnavailableView from "@/features/product/ProductUnavailableView";
import { getCachedCategoryTree, getCachedProduct } from "@/lib/api/cached";
import { prerenderSafe } from "@/lib/api/prerender";
import ProductReviewsSkeleton from "./components/ProductReviewsSkeleton";
import ProductSellerIntro from "./components/ProductSellerIntro";
import { productDetailView } from "./detailView";
import ProductDetailLayout, {
	productSellerRecord,
} from "./ProductDetailLayout";
import ReviewsAsync from "./ReviewsAsync";
import SellerIntroAsync from "./SellerIntroAsync";

interface Props {
	productId: string;
}

export default async function ProductDetailPage({ productId: id }: Props) {
	const [product, categories] = await Promise.all([
		getCachedProduct(id).catch(prerenderSafe(null)),
		getCachedCategoryTree().catch(prerenderSafe([])),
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
