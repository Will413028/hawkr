import type * as NextIntl from "next-intl";
import { messagesFor } from "@/lib/intl/config";

export async function nextIntlZhTW(
	importOriginal: () => Promise<typeof NextIntl>,
) {
	const actual = await importOriginal();
	const translators = new Map<string | undefined, unknown>();
	return {
		...actual,
		useLocale: () => "zh-TW",
		useTranslations: (namespace?: string) => {
			if (!translators.has(namespace))
				translators.set(
					namespace,
					actual.createTranslator({
						locale: "zh-TW",
						messages: messagesFor("zh-TW"),
						namespace: namespace as never,
					}),
				);
			return translators.get(namespace);
		},
	};
}
