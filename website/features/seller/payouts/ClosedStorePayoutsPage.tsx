"use client";

import { errorText } from "@hawkr/api/connect/errors";
import {
	type ClosedStorePayout,
	OnboardingTaskState,
} from "@hawkr/api/gen/hawkr/seller/v1alpha1/seller_pb";
import { useTranslations } from "next-intl";
import * as React from "react";
import { SellerPageShell } from "@/components/shared/SellerPageShell";
import { Card } from "@/components/ui/Card";
import { SellerCardGridSkeleton } from "@/features/seller-center/components/SellerSkeletons";
import { PaymentAccountSection } from "@/features/seller-center/profile/certifications/PaymentAccountSection";
import { useClosedStorePayouts } from "@/lib/hooks/useSellerSelf";
import { useDefaultErrorText } from "@/lib/i18n/ui-text";
import { useObservedRouter } from "@/lib/navigation/use-observed-router";

export default function ClosedStorePayoutsPage() {
	const t = useTranslations("seller.closing");
	const defaults = useDefaultErrorText();
	const router = useObservedRouter("seller_closed_payouts");
	const { stores, loading, error, refetch } = useClosedStorePayouts();
	const nothingToShow = !loading && stores !== null && stores.length === 0;

	React.useEffect(() => {
		if (nothingToShow) router.replace("/account");
	}, [nothingToShow, router]);

	if (stores && stores.length > 0) {
		return (
			<SellerPageShell title={t("closedTitle")}>
				<Card className="p-5">
					<p className="m-0 text-sm leading-[1.6] text-[var(--hkui-foreground-soft)]">
						{t("payoutNotice")}
					</p>
				</Card>
				{stores.map((store) => (
					<OwedStore key={store.storeId} store={store} refetch={refetch} />
				))}
			</SellerPageShell>
		);
	}
	return (
		<SellerPageShell title={t("closedTitle")}>
			{error ? (
				<Card className="p-5">
					<p className="m-0 text-sm" role="alert">
						{errorText(error, defaults)}
					</p>
				</Card>
			) : (
				<SellerCardGridSkeleton />
			)}
		</SellerPageShell>
	);
}

function OwedStore({
	store,
	refetch,
}: {
	store: ClosedStorePayout;
	refetch: () => Promise<unknown>;
}) {
	const headingId = React.useId();
	const task = store.paymentTask;
	return (
		<section className="flex flex-col gap-3" aria-labelledby={headingId}>
			<h2 id={headingId} className="m-0 text-base font-extrabold">
				{store.storeName}
			</h2>
			<PaymentAccountSection
				closedStore={store}
				platformApproved={
					task !== undefined && task.state !== OnboardingTaskState.LOCKED
				}
				task={task}
				summary={{ loading: false, error: null, refetch }}
			/>
		</section>
	);
}
