"use client";

import { useTranslations } from "next-intl";
import AppIcon from "@/components/shared/AppIcon";
import Link from "@/components/shared/Link";
import { Card } from "@/components/ui/Card";
import { usePayoutStores } from "@/lib/hooks/useSellerEarnings";
import { hasOperatingStore } from "@/lib/seller/earnings";
import { EARNINGS_PATH } from "@/lib/seller/earnings-path";

export default function PayoutsAccountEntry() {
	const t = useTranslations("sellerCenter.earnings");
	const { stores } = usePayoutStores();
	if (!stores?.length || hasOperatingStore(stores)) return null;
	return (
		<Card
			as={Link}
			href={EARNINGS_PATH}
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
