import { getTranslations } from "next-intl/server";
import DelegationActivityPage from "@/features/seller-delegation-activity/DelegationActivityPage";

export async function generateMetadata({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const { locale } = await params;
	const t = await getTranslations({
		locale,
		namespace: "seller.delegationActivity",
	});
	return { title: t("title") };
}

export default function Page() {
	return <DelegationActivityPage />;
}
