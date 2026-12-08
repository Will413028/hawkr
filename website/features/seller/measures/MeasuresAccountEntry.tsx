"use client";

import AppIcon from "@/components/shared/AppIcon";
import Link from "@/components/shared/Link";
import { Card } from "@/components/ui/Card";
import { useHasMeasures } from "@/lib/hooks/useSellerMeasures";
import { MEASURES_PATH } from "./measureDisplay";

export default function MeasuresAccountEntry() {
	const hasMeasures = useHasMeasures();
	if (!hasMeasures) return null;
	return (
		<Card
			as={Link}
			href={MEASURES_PATH}
			isHoverable
			className="flex items-center gap-3 p-4 no-underline"
		>
			<AppIcon name="shield-fail" size={24} />
			<span className="flex-1 text-[0.9375rem] font-bold text-[var(--hkui-foreground)]">
				措施與申覆
			</span>
			<AppIcon name="arrow-right" size={16} />
		</Card>
	);
}
