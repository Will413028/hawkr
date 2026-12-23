import { getTranslations } from "next-intl/server";
import AfterSalesListClient from "@/features/account/screens/after-sales/AfterSalesListClient";

export async function generateMetadata({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const { locale } = await params;
	const t = await getTranslations({ locale, namespace: "afterSales" });
	return { title: t("title") };
}

export default function Page() {
	return <AfterSalesListClient />;
}
