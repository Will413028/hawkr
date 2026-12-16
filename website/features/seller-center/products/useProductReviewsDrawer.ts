"use client";

import * as React from "react";

export interface ProductReviewsTarget {
	id: string;
	name: string;

	image?: string;
}

export function useProductReviewsDrawer() {
	const [reviewsTarget, setReviewsTarget] =
		React.useState<ProductReviewsTarget | null>(null);

	const openReviews = React.useCallback((target: ProductReviewsTarget) => {
		setReviewsTarget(target);
	}, []);
	const closeReviews = React.useCallback(() => setReviewsTarget(null), []);

	return { reviewsTarget, openReviews, closeReviews };
}
