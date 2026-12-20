"use client";

import { useEffect } from "react";
import { trackViewItem } from "@/lib/analytics/events";
import type { GA4Item } from "@/lib/analytics/types";

export default function ViewItemTracker({
	item,
	currency,
}: {
	item: GA4Item;
	currency: string | undefined;
}) {
	useEffect(() => {
		trackViewItem(item, currency);
	}, [item, currency]);
	return null;
}
