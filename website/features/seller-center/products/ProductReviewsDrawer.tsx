"use client";

import { Drawer } from "@/components/shared/Drawer";
import ProductReviewsPanel from "./ProductReviewsPanel";
import type { ProductReviewsTarget } from "./useProductReviewsDrawer";

export default function ProductReviewsDrawer({
	target,
	onClose,
}: {
	target: ProductReviewsTarget | null;
	onClose: () => void;
}) {
	return (
		<Drawer
			open={target !== null}
			onClose={onClose}
			side="right"
			title={target ? `「${target.name}」的買家評論` : "買家評論"}
			closeLabel="關閉評論"
			className="max-w-xl"
		>
			{target ? (
				<ProductReviewsPanel
					key={target.id}
					productId={target.id}
					productImage={target.image}
				/>
			) : null}
		</Drawer>
	);
}
