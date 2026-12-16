import { getCachedProductReviews } from "@/lib/api/cached";
import ProductReviewsSection from "./components/ProductReviewsSection";
import ProductReviewsUnavailable from "./components/ProductReviewsUnavailable";
import { mapLiveReviews } from "./deriveDetailLayoutProps";

export default async function ReviewsAsync({
	productId,
}: {
	productId: string;
}) {
	const reviewsResult = await getCachedProductReviews(productId, 6).catch(
		() => undefined,
	);
	if (reviewsResult === undefined) return <ProductReviewsUnavailable />;
	const { reviews, total } = mapLiveReviews(reviewsResult);
	return (
		<ProductReviewsSection reviews={reviews} reviewTotal={total} reportable />
	);
}
