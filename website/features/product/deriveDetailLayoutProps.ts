import { formatTaipeiDate } from "@/lib/date/taipei";
import type { Review } from "@/lib/reviews/repo";
import type { ProductReview } from "./ProductDetailLayout";

export function mapLiveReviews(
	reviewsResult: { reviews: Review[]; total: number } | null,
): { reviews: ProductReview[]; total: number } {
	const total = reviewsResult?.total ?? 0;
	const reviews: ProductReview[] = (reviewsResult?.reviews ?? []).map((rv) => ({
		id: rv.id,
		author: rv.username,
		isMine: rv.isMine,
		avatar: rv.avatarUrl ?? "",
		rating: rv.rating,
		text: rv.content,
		photos: rv.imageUrls,
		created_at: rv.createdAt,
		date: formatTaipeiDate(rv.createdAt),
	}));
	return { reviews, total };
}
