export interface PurchaseAvailability {
	unavailable: boolean;
	canSubscribeRestock: boolean;
	label: "已售完" | "暫不可購買";
}

export function derivePurchaseAvailability({
	available,
	stock,
}: {
	available: boolean;
	stock?: number;
}): PurchaseAvailability {
	const soldOut = typeof stock === "number" && stock <= 0;
	return {
		unavailable: !available,
		canSubscribeRestock: !available && soldOut,
		label: !available && !soldOut ? "暫不可購買" : "已售完",
	};
}
