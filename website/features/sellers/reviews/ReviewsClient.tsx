"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import Pagination from "@/components/shared/Pagination";
import Button from "@/components/ui/Button";
import { useUrlPageParam } from "@/lib/hooks/useUrlPageParam";
import { fetchStoreReviewsAtPage } from "@/lib/reviews/repo";
import ReviewList, { type SellerReviewItem } from "./ReviewList";
import { sellerReviewItem } from "./reviewItem";

interface ReviewsClientProps {
	sellerId: string;

	statsCard: React.ReactNode;

	initialReviews: SellerReviewItem[];
	initialTotalPages: number;

	paginationWrapper?: (pagination: React.ReactNode) => React.ReactNode;
}

export default function ReviewsClient({
	sellerId,
	statsCard,
	initialReviews,
	initialTotalPages,
	paginationWrapper,
}: ReviewsClientProps) {
	const tError = useTranslations("errors.review");
	const [currentPage, setPage] = useUrlPageParam();

	const [reviews, setReviews] = React.useState(initialReviews);
	const [totalPages, setTotalPages] = React.useState(initialTotalPages);
	const [pending, setPending] = React.useState(false);
	const [failed, setFailed] = React.useState(false);
	const [reloadKey, setReloadKey] = React.useState(0);

	React.useEffect(() => {
		void reloadKey;
		if (currentPage <= 1) {
			setReviews(initialReviews);
			setTotalPages(initialTotalPages);
			setPending(false);
			setFailed(false);
			return;
		}
		let active = true;
		const ac = new AbortController();
		setPending(true);
		setFailed(false);
		fetchStoreReviewsAtPage(sellerId, currentPage, { signal: ac.signal })
			.then((data) => {
				if (!active) return;
				setReviews(data.reviews.map(sellerReviewItem));
			})
			.catch(() => {
				if (active) setFailed(true);
			})
			.finally(() => {
				if (active) setPending(false);
			});
		return () => {
			active = false;
			ac.abort();
		};
	}, [sellerId, currentPage, initialReviews, initialTotalPages, reloadKey]);

	const retryButton = (
		<Button
			type="button"
			color="primary"
			onClick={() => setReloadKey((value) => value + 1)}
		>
			重新載入
		</Button>
	);
	const pagination = (
		<Pagination
			current={currentPage}
			total={totalPages}
			onPageChange={setPage}
		/>
	);
	return (
		<>
			<span data-hk-page-content-ready="seller-storefront" hidden />
			<div className="glass-card glass-card--lg" style={{ marginTop: 24 }}>
				{statsCard}
				{failed ? (
					<div>
						<p className="seller-profile__error" role="alert">
							{tError("unavailable")}
						</p>
						{(paginationWrapper ?? ((node) => node))(retryButton)}
					</div>
				) : (
					<ReviewList reviews={reviews} busy={pending} />
				)}
			</div>
			{paginationWrapper ? paginationWrapper(pagination) : pagination}
		</>
	);
}
