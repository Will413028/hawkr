"use client";

import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { Tabs } from "@/components/ui/Tabs";
import PendingReviewsList from "./PendingReviewsList";
import ReviewedList from "./ReviewedList";

export default function ReviewsClient() {
	return (
		<div className="bg-transparent">
			<SellerPageShell
				title="我的評價"
				subtitle="撰寫待評價訂單，或回顧寫過的評價"
			>
				<Tabs
					fullWidth
					items={[
						{ key: "todo", label: "待評價", content: <PendingReviewsList /> },
						{ key: "done", label: "已評價", content: <ReviewedList /> },
					]}
				/>
			</SellerPageShell>
		</div>
	);
}
