import { defineRouting } from "next-intl/routing";
import { allRoutableLocales, defaultLocale } from "@/lib/intl/locales";

export const routing = defineRouting({
	locales: allRoutableLocales(),
	defaultLocale,
	localePrefix: "as-needed",
	localeDetection: false,
	localeCookie: false,
	alternateLinks: false,
});
