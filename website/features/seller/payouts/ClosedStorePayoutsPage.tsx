"use client";

import { errorText } from "@hawkr/api/connect/errors";
import { OnboardingTaskState } from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { useTranslations } from "next-intl";
import * as React from "react";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { Card } from "@/components/ui/Card";
import { SellerCardGridSkeleton } from "@/features/seller-center/components/SellerSkeletons";
import { PaymentAccountSection } from "@/features/seller-center/profile/certifications/PaymentAccountSection";
import { useClosedStore, useMyOnboarding } from "@/lib/hooks/useSellerSelf";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";
import { paymentAccountTask } from "@/lib/seller/onboarding-summary";
import {
	isClosedWithUnsettledPayouts,
	isStoreMissing,
} from "@/lib/seller/store";

export default function ClosedStorePayoutsPage() {
	const t = useTranslations("seller.closing");
	const defaults = useDefaultErrorText();
	const router = useObservedRouter("seller_closed_payouts");
	const store = useClosedStore();
	const owed = isClosedWithUnsettledPayouts(store.data);
	const nothingToShow =
		!store.loading &&
		(isStoreMissing(store.error) || (store.data !== null && !owed));

	React.useEffect(() => {
		if (nothingToShow) router.replace("/account");
	}, [nothingToShow, router]);

	if (owed) return <OwedPayouts />;
	return (
		<SellerPageShell title={t("closedTitle")}>
			{store.error && !isStoreMissing(store.error) ? (
				<Card className="p-5">
					<p className="m-0 text-sm" role="alert">
						{errorText(store.error, defaults)}
					</p>
				</Card>
			) : (
				<SellerCardGridSkeleton />
			)}
		</SellerPageShell>
	);
}

function OwedPayouts() {
	const t = useTranslations("seller.closing");
	const { onboarding, loading, error, refetch } = useMyOnboarding({
		withoutSellerRole: true,
	});
	const task = paymentAccountTask(onboarding);
	return (
		<SellerPageShell title={t("closedTitle")}>
			<Card className="p-5">
				<p className="m-0 text-sm leading-[1.6] text-[var(--hkui-foreground-soft)]">
					{t("payoutNotice")}
				</p>
			</Card>
			<PaymentAccountSection
				closedStore
				platformApproved={
					task !== undefined && task.state !== OnboardingTaskState.LOCKED
				}
				task={task}
				summary={{ loading, error, refetch }}
			/>
		</SellerPageShell>
	);
}
