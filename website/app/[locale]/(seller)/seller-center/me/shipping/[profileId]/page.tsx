import { getTranslations } from "next-intl/server";
import ShippingProfileEditorClient from "@/features/seller-center/profile/shipping/ShippingProfileEditorClient";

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
	return { title: t("editor.metadataTitle") };
}

export default async function Page({
	params,
}: {
	params: Promise<{ profileId: string }>;
}) {
	const { profileId } = await params;
	return <ShippingProfileEditorClient profileId={profileId} />;
}
