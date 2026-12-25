"use client";

import dynamic from "next/dynamic";
import { useTranslations } from "next-intl";
import * as React from "react";
import { Card } from "@/components/ui/Card";
import { usePayoutView } from "@/lib/hooks/useSellerEarnings";
import { createPayoutView } from "@/lib/seller/earnings";
import LoadFailure from "./LoadFailure";

const EmbeddedPayouts = dynamic(() => import("./EmbeddedPayouts"), {
	ssr: false,
});

export default function PayoutViewSection({ storeId }: { storeId: string }) {
	const t = useTranslations("sellerCenter.earnings.payouts");
	const { view, error, refetch } = usePayoutView(storeId);
	const [loadFailed, setLoadFailed] = React.useState(false);
	const firstSecret = React.useRef<string | null>(null);

	const retry = () => {
		setLoadFailed(false);
		void refetch();
	};

	if (error || loadFailed) {
		return (
			<Card className="p-5">
				<LoadFailure onRetry={retry} />
			</Card>
		);
	}
	if (view?.kind !== "embedded") return null;

	const fetchClientSecret = async () => {
		if (firstSecret.current !== view.clientSecret) {
			firstSecret.current = view.clientSecret;
			return view.clientSecret;
		}
		const next = await createPayoutView(storeId);
		if (next.kind !== "embedded") {
			throw new Error("payout session is unavailable");
		}
		return next.clientSecret;
	};

	return (
		<Card className="flex flex-col gap-3 p-5">
			<h2 className="m-0 text-base font-bold">{t("title")}</h2>
			<EmbeddedPayouts
				publishableKey={view.publishableKey}
				fetchClientSecret={fetchClientSecret}
				onLoadError={() => setLoadFailed(true)}
			/>
		</Card>
	);
}
