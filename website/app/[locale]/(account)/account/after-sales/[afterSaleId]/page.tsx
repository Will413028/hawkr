import { getTranslations } from "next-intl/server";
import AfterSaleDetailClient from "@/features/account/screens/after-sales/AfterSaleDetailClient";

export async function generateMetadata({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const { locale } = await params;
	const t = await getTranslations({ locale, namespace: "afterSales" });
	return { title: t("title") };
}

export default async function Page({
	params,
}: {
	params: Promise<{ afterSaleId: string }>;
}) {
	const { afterSaleId } = await params;
	return <AfterSaleDetailClient afterSaleId={afterSaleId} />;
}
