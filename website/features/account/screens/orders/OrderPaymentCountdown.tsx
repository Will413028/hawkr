"use client";

import { useTranslations } from "next-intl";
import * as React from "react";
import AppIcon from "@/components/shared/AppIcon";

function clock(ms: number): string {
	const total = Math.floor(ms / 1000);
	const hours = Math.floor(total / 3600);
	const minutes = Math.floor((total % 3600) / 60);
	const seconds = String(total % 60).padStart(2, "0");
	return hours > 0
		? `${hours}:${String(minutes).padStart(2, "0")}:${seconds}`
		: `${minutes}:${seconds}`;
}

export default function OrderPaymentCountdown({
	deadline,
	className,
}: {
	deadline: number;
	className?: string;
}) {
	const t = useTranslations("buyerOrders.countdown");
	const [now, setNow] = React.useState(() => Date.now());

	React.useEffect(() => {
		setNow(Date.now());
		const id = window.setInterval(() => setNow(Date.now()), 1_000);
		return () => window.clearInterval(id);
	}, []);

	const remaining = deadline - now;
	const expired = remaining <= 0;

	return (
		<span className={className} data-expired={expired || undefined}>
			<AppIcon name="clock" size={14} />
			{expired ? t("expired") : t("remaining", { time: clock(remaining) })}
		</span>
	);
}
