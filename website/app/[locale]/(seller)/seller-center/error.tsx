"use client";

import { useTranslations } from "next-intl";
import ErrorState from "@/components/shared/ErrorState";

export default function SellerCenterError({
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
			title={te("sellerCenterTitle")}
			description={te("sellerCenterDescription")}
			homeHref="/seller-center"
			homeLabel={te("sellerCenterHome")}
		/>
	);
}
