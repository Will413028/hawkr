"use client";

import { useEffect } from "react";
import { trackViewItem } from "@/lib/analytics/events";
import type { GA4Item } from "@/lib/analytics/types";

export default function ViewItemTracker({ item }: { item: GA4Item }) {
	useEffect(() => {
		trackViewItem(item);
	}, [item]);
	return null;
}
