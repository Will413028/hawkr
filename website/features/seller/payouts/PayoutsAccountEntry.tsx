"use client";

import { useTranslations } from "next-intl";
import AppIcon from "@/components/shared/AppIcon";
import Link from "@/components/shared/Link";
import { Card } from "@/components/ui/Card";
import { useClosedStorePayouts } from "@/lib/hooks/useSellerSelf";
import { PAYOUTS_PATH } from "./paths";

export default function PayoutsAccountEntry() {
	const t = useTranslations("seller.closing");
	const { stores } = useClosedStorePayouts();
	if (!stores?.length) return null;
	return (
		<Card
			as={Link}
			href={PAYOUTS_PATH}
			isHoverable
			className="flex items-center gap-3 p-4 no-underline"
		>
			<AppIcon name="wallet" size={24} />
			<span className="flex-1 text-[0.9375rem] font-bold text-[var(--hkui-foreground)]">
				{t("viewEarnings")}
			</span>
			<AppIcon name="arrow-right" size={16} />
		</Card>
	);
}
