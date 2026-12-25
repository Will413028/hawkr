import { getTranslations } from "next-intl/server";
import { Suspense } from "react";
import ClosedStorePayoutsPage from "@/features/seller/payouts/ClosedStorePayoutsPage";

export async function generateMetadata({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const { locale } = await params;
	const t = await getTranslations({ locale, namespace: "seller.closing" });
	return { title: t("closedTitle") };
}

export default function Page() {
	return (
		<Suspense>
			<ClosedStorePayoutsPage />
		</Suspense>
	);
}
