"use client";

import dynamic from "next/dynamic";
import { useTranslations } from "next-intl";
import * as React from "react";
import { Card } from "@/components/ui/Card";
import { usePayoutView } from "@/lib/hooks/useSellerEarnings";
import { createPayoutView, type PayoutView } from "@/lib/seller/earnings";
import { oneTimeClientSecret } from "@/lib/seller/payment-onboarding";
import LoadFailure from "./LoadFailure";

const EmbeddedPayouts = dynamic(() => import("./EmbeddedPayouts"), {
	ssr: false,
});

export default function PayoutViewSection({ storeId }: { storeId: string }) {
	const t = useTranslations("sellerCenter.earnings.payouts");
	const { view, error, refetch } = usePayoutView(storeId);
	const [loadFailed, setLoadFailed] = React.useState(false);

	const retry = async () => {
		const result = await refetch();
		if (result.isSuccess) setLoadFailed(false);
	};

	if (error || loadFailed) {
		return (
			<Card className="p-5">
				<LoadFailure onRetry={() => void retry()} />
			</Card>
		);
	}
	if (view?.kind !== "embedded") return null;

	return (
		<Card className="flex flex-col gap-3 p-5">
			<h2 className="m-0 text-base font-bold">{t("title")}</h2>
			<EmbeddedView
				storeId={storeId}
				view={view}
				onLoadError={() => setLoadFailed(true)}
			/>
		</Card>
	);
}

async function renewedSecret(storeId: string): Promise<string> {
	const next = await createPayoutView(storeId);
	if (next.kind !== "embedded") {
		throw new Error("payout session is unavailable");
	}
	return next.clientSecret;
}

function EmbeddedView({
	storeId,
	view,
	onLoadError,
}: {
	storeId: string;
	view: Extract<PayoutView, { kind: "embedded" }>;
	onLoadError: () => void;
}) {
	const [fetchClientSecret] = React.useState(() =>
		oneTimeClientSecret(view.clientSecret, () => renewedSecret(storeId)),
	);
	return (
		<EmbeddedPayouts
			publishableKey={view.publishableKey}
			fetchClientSecret={fetchClientSecret}
			onLoadError={onLoadError}
		/>
	);
}
