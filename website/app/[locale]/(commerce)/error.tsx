"use client";

import { useTranslations } from "next-intl";
import ErrorState from "@/components/shared/ErrorState";

export default function CommerceError({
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
			title={te("commerceTitle")}
			description={
				<>
					{te("commerceDescription")}
					<br />
					{te("commerceHint")}
				</>
			}
			homeHref="/cart"
			homeLabel={te("commerceHome")}
		/>
	);
}
