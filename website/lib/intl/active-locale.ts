import { type AppLocale, defaultLocale } from "./locales";

let current: AppLocale = defaultLocale;

const isBrowser = () => typeof window !== "undefined";

export function setActiveLocale(locale: AppLocale): void {
	if (isBrowser()) current = locale;
}

export function activeLocale(): AppLocale {
	if (!isBrowser()) {
		throw new Error(
			"activeLocale() is browser-only: server code must pass the locale of the route it renders",
		);
	}
	return current;
}
