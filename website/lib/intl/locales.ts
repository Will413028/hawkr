import { currentFlavor, type Flavor } from "../config/flavor";

export const supportedLocales = ["zh-TW", "en"] as const;
export type AppLocale = (typeof supportedLocales)[number];

export const defaultLocale = "zh-TW" satisfies AppLocale;

export type Surface = "buyer" | "seller";

export const publishedLocales = {
	buyer: ["zh-TW"],
	seller: ["zh-TW"],
} as const satisfies Record<Surface, readonly AppLocale[]>;

export const LAUNCH_BLOCKERS: readonly string[] = [
	"語言切換器（設計要 Will 同意；網址不依瀏覽器語言導向，切換器是讀者進 /en 的唯一入口）",
	"/en 之下不存在的網址回語系正確的 404（目前回預設語系的 global-not-found）",
	"該介面在該語系下沒有未翻譯的文字，含 lib/seo/metadata.ts 的 EN_IDENTITY.description（ADR 發佈門檻）",
];

let publishedOverride: Record<Surface, readonly AppLocale[]> | null = null;

export function publishedFor(surface: Surface): readonly AppLocale[] {
	return (publishedOverride ?? publishedLocales)[surface];
}

export function __setPublishedLocalesForTest(
	next: Record<Surface, readonly AppLocale[]> | null,
): void {
	publishedOverride = next;
}

export function isAppLocale(locale: unknown): locale is AppLocale {
	return (
		typeof locale === "string" &&
		(supportedLocales as readonly string[]).includes(locale)
	);
}

export function routableLocales(
	surface: Surface,
	flavor: Flavor = currentFlavor(),
): readonly AppLocale[] {
	return flavor === "dev" ? supportedLocales : publishedFor(surface);
}

export function allRoutableLocales(
	flavor: Flavor = currentFlavor(),
): readonly AppLocale[] {
	const surfaces = Object.keys(publishedLocales) as Surface[];
	return supportedLocales.filter((locale) =>
		surfaces.some((surface) =>
			routableLocales(surface, flavor).includes(locale),
		),
	);
}

export function resolveRoutableLocale(
	raw: unknown,
	flavor: Flavor = currentFlavor(),
): AppLocale | null {
	return isAppLocale(raw) && allRoutableLocales(flavor).includes(raw)
		? raw
		: null;
}
