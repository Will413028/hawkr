"use client";

import { useTranslations } from "next-intl";
import Button from "@/components/ui/Button";

export default function LoadFailure({ onRetry }: { onRetry: () => void }) {
	const t = useTranslations("sellerCenter.earnings");
	return (
		<div role="alert" className="flex flex-col items-start gap-2">
			<p className="m-0 text-sm">{t("loadFailed")}</p>
			<Button size="sm" variant="bordered" color="default" onClick={onRetry}>
				{t("retry")}
			</Button>
		</div>
	);
}
