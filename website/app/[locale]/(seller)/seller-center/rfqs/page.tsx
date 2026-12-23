import { getTranslations } from "next-intl/server";
import SellerRfqsPage from "@/features/seller-center/rfqs/SellerRfqsPage";

export async function generateMetadata({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const { locale } = await params;
	const t = await getTranslations({ locale, namespace: "sellerRfqs" });
	return { title: t("metadataTitle") };
}

export default function Page() {
	return <SellerRfqsPage />;
}
