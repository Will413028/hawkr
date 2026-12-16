import { createTranslator } from "next-intl";
import { messagesFor } from "@/lib/intl/config";
import { localeFromParam } from "@/lib/seo/metadata";

export function sellerMessagesText(locale: string) {
	const t = createTranslator({
		locale: localeFromParam(locale),
		messages: messagesFor(localeFromParam(locale)),
		namespace: "seller",
	});
	return {
		notFound: () => t("notFound"),
		title: (name: string) => t("messagesTitle", { name }),
	};
}
