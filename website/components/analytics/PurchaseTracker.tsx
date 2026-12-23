"use client";

import { useEffect, useRef } from "react";
import { trackPurchase } from "@/lib/analytics/events";
import {
	clearPendingPurchase,
	markPurchaseTracked,
	readPendingPurchase,
} from "@/lib/analytics/purchase-store";
import { orderingAppClient } from "@/lib/connect/ordering";

export default function PurchaseTracker({
	fallbackOrderNo,
}: {
	fallbackOrderNo?: string;
}) {
	const firedRef = useRef(false);
	useEffect(() => {
		if (firedRef.current) return;
		firedRef.current = true;
		const pending = readPendingPurchase();
		const orderNos =
			pending.orderNos.length > 0
				? pending.orderNos
				: fallbackOrderNo
					? [fallbackOrderNo]
					: [];
		if (orderNos.length === 0) return;
		void (async () => {
			for (const orderNo of orderNos) {
				if (!markPurchaseTracked(orderNo)) continue;
				try {
					const { order } = await orderingAppClient().getOrder({ orderNo });
					if (order) trackPurchase(order, pending.currency);
				} catch {}
			}
			clearPendingPurchase();
		})();
	}, [fallbackOrderNo]);
	return null;
}
