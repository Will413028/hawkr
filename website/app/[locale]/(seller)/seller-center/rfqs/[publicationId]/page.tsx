import { getTranslations } from "next-intl/server";
import SellerRfqDetailPage from "@/features/seller-center/rfqs/SellerRfqDetailPage";

export async function generateMetadata({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const { locale } = await params;
	const t = await getTranslations({ locale, namespace: "sellerRfqs" });
	return { title: t("metadataTitle") };
}

export default async function Page({
	params,
}: {
	params: Promise<{ publicationId: string }>;
}) {
	const { publicationId } = await params;
	return (
		<SellerRfqDetailPage key={publicationId} publicationId={publicationId} />
	);
}
