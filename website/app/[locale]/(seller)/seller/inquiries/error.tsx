"use client";

import { useTranslations } from "next-intl";
import ErrorState from "@/components/shared/ErrorState";

export default function SellerInquiriesError({
	error,
	reset,
}: {
	error: Error & { digest?: string };
	reset: () => void;
}) {
	const t = useTranslations("seller.inquiries");
	return (
		<ErrorState
			error={error}
			reset={reset}
			title={t("error.title")}
			description={t("error.description")}
			homeHref="/seller/inquiries"
			homeLabel={t("error.home")}
		/>
	);
}
