import { getTranslations } from "next-intl/server";
import { Suspense } from "react";
import EarningsPage from "@/features/seller-center/earnings/EarningsPage";

export async function generateMetadata({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const { locale } = await params;
	const t = await getTranslations({
		locale,
		namespace: "sellerCenter.earnings",
	});
	return { title: t("title") };
}

export default function Page() {
	return (
		<Suspense>
			<EarningsPage />
		</Suspense>
	);
}
