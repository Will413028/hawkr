"use client";

import { useTranslations } from "next-intl";
import ErrorState from "@/components/shared/ErrorState";

export default function SellerMeasuresError({
	error,
	reset,
}: {
	error: Error & { digest?: string };
	reset: () => void;
}) {
	const te = useTranslations("errors.shell");
	return (
		<ErrorState
			error={error}
			reset={reset}
			title={te("measuresTitle")}
			description={te("measuresDescription")}
			homeHref="/seller/measures"
			homeLabel={te("measuresHome")}
		/>
	);
}
