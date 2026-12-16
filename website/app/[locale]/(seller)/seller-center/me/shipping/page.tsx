import { getTranslations } from "next-intl/server";
import ShippingClient from "@/features/seller-center/profile/shipping/ShippingClient";

export async function generateMetadata({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const { locale } = await params;
	const t = await getTranslations({ locale, namespace: "sellerShippingFee" });
	return { title: t("metadataTitle") };
}

export default function Page() {
	return <ShippingClient />;
}
