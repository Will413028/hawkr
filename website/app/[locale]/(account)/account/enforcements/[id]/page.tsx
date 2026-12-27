import { createTranslator } from "next-intl";
import EnforcementDetailClient from "@/features/account/screens/enforcements/EnforcementDetailClient";
import { messagesFor } from "@/lib/intl/config";
import { localeFromParam } from "@/lib/seo/metadata";

export async function generateMetadata({
	params,
}: {
	params: Promise<{ locale: string; id: string }>;
}) {
	const locale = localeFromParam((await params).locale);
	const t = createTranslator({
		locale,
		messages: messagesFor(locale),
		namespace: "account.enforcements",
	});
	return { title: t("detailTitle") };
}

export default async function Page({
	params,
}: {
	params: Promise<{ id: string }>;
}) {
	const { id } = await params;
	return <EnforcementDetailClient enforcementId={id} />;
}
