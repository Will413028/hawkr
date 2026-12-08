import { createTranslator } from "next-intl";
import { messagesFor } from "@/lib/intl/config";
import { localeFromParam } from "@/lib/seo/metadata";

export function sellerNotFoundTitle(locale: string): string {
	const pageLocale = localeFromParam(locale);
	return createTranslator({
		locale: pageLocale,
		messages: messagesFor(pageLocale),
		namespace: "seller",
	})("notFound");
}
