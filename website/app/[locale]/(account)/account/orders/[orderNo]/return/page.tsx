import { getTranslations } from "next-intl/server";
import ReturnClient from "@/features/account/screens/orders/ReturnClient";

export async function generateMetadata({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const { locale } = await params;
	const t = await getTranslations({ locale, namespace: "afterSales" });
	return { title: t("applyTitle") };
}

export default async function Page({
	params,
}: {
	params: Promise<{ orderNo: string }>;
}) {
	const { orderNo } = await params;
	return <ReturnClient orderNo={orderNo} />;
}
