"use client";

import { useTranslations } from "next-intl";
import Button from "@/components/ui/Button";
import type { OrderPlacement } from "../useOrderPlacement";
import { CheckoutNotice } from "./CheckoutSections";

export function placementBlocks(placement: OrderPlacement): boolean {
	return placement.status !== "ready" || placement.uncertain !== null;
}

export default function PlacementScreen({
	placement,
}: {
	placement: OrderPlacement;
}) {
	const t = useTranslations("checkout");
	const commonText = useTranslations("common");
	if (placement.status === "check-failed") {
		return (
			<CheckoutNotice message={placement.checkError} link={false}>
				<Button
					type="button"
					variant="bordered"
					size="sm"
					onClick={placement.recheck}
				>
					{commonText("retry")}
				</Button>
			</CheckoutNotice>
		);
	}
	if (placement.status !== "ready" || !placement.uncertain) {
		return <CheckoutNotice message={t("loading")} link={false} busy />;
	}
	return (
		<CheckoutNotice message={t("maybePlaced")} link={false}>
			{placement.uncertain.message ? (
				<p role="alert" className="m-0 text-xs text-foreground-soft">
					{placement.uncertain.message}
				</p>
			) : null}
			{placement.uncertain.unsendable ? null : (
				<Button
					type="button"
					size="sm"
					disabled={placement.submitting}
					isLoading={placement.submitting}
					loadingLabel={t("placing")}
					onClick={placement.resend}
				>
					{t("resend")}
				</Button>
			)}
			<Button href="/account/orders" variant="bordered" size="sm">
				{t("viewOrders")}
			</Button>
			<Button
				type="button"
				variant="light"
				color="default"
				size="sm"
				disabled={placement.submitting}
				onClick={placement.discard}
			>
				{t("discardAttempt")}
			</Button>
		</CheckoutNotice>
	);
}
