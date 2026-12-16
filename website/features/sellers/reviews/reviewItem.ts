import type { Review } from "@/lib/reviews/repo";
import type { SellerReviewItem } from "./ReviewList";

export function sellerReviewItem(review: Review): SellerReviewItem {
	return {
		id: review.id,
		author: review.username,
		avatar: review.avatarUrl,
		rating: review.rating,
		createdAt: review.createdAt,
		content: review.content,
		images: review.imageUrls,
		skuName: review.skuName,
		productImageUrl: review.productImageUrl,
		productId: review.productId,
		isMine: review.isMine,
	};
}
