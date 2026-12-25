import { createTranslator } from "next-intl";
import type { ErrorRef } from "@/lib/errors/coded";
import { activeLocale } from "@/lib/intl/active-locale";
import { type AppLocale, messagesFor } from "@/lib/intl/config";

export function errorRefTextFor(locale: AppLocale, ref: ErrorRef): string {
	const t = createTranslator({
		locale,
		messages: messagesFor(locale),
		namespace: "errors",
	}) as unknown as (key: string, values?: ErrorRef["values"]) => string;
	return t(ref.code, ref.values);
}

export function clientErrorText(ref: ErrorRef): string {
	return errorRefTextFor(activeLocale(), ref);
}
