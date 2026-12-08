import {
	type AppLocale,
	defaultLocale,
	supportedLocales,
} from "@/lib/intl/locales";

export function requestLocale(params: URLSearchParams): AppLocale {
	const raw = params.get("locale");
	return (supportedLocales as readonly string[]).includes(raw ?? "")
		? (raw as AppLocale)
		: defaultLocale;
}
