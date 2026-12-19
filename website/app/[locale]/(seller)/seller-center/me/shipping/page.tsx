import { getTranslations } from "next-intl/server";
import ShippingProfilesClient from "@/features/seller-center/profile/shipping/ShippingProfilesClient";

export async function generateMetadata({
	params,
}: {
	params: Promise<{ locale: string }>;
}) {
	const { locale } = await params;
	const t = await getTranslations({
		locale,
		namespace: "sellerShippingProfiles",
	});
	return { title: t("metadataTitle") };
}

export default function Page() {
	return <ShippingProfilesClient />;
}
