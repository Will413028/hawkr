import {
	type AppLocale,
	allRoutableLocales,
	defaultLocale,
	routableLocales,
	type Surface,
	supportedLocales,
} from "./locales";

export const NON_LOCALIZED_PREFIXES = ["/api", "/adm", "/.well-known"] as const;

export const NON_LOCALIZED_EXACT = [
	"/sentinel",
	"/apple-icon",
	"/opengraph-image",
	"/apple-app-site-association",
] as const;

const SELLER_SURFACE_PREFIXES = [
	"/seller",
	"/seller-center",
	"/seller-app",
] as const;

function underPrefix(pathname: string, prefix: string): boolean {
	return pathname === prefix || pathname.startsWith(`${prefix}/`);
}

export function isNonLocalizedPath(pathname: string): boolean {
	return (
		(NON_LOCALIZED_EXACT as readonly string[]).includes(pathname) ||
		NON_LOCALIZED_PREFIXES.some((prefix) => underPrefix(pathname, prefix))
	);
}

export const PUBLIC_DIRECTORIES = ["brand", "placeholders"] as const;

export const GENERATED_ROOT_FILES = [
	"/robots.txt",
	"/sitemap.xml",
	"/manifest.webmanifest",
	"/icon.svg",
] as const;

function isStaticFilePath(pathname: string): boolean {
	return (
		(GENERATED_ROOT_FILES as readonly string[]).includes(pathname) ||
		PUBLIC_DIRECTORIES.some((dir) => pathname.startsWith(`/${dir}/`))
	);
}

export function isLocalizablePagePath(pathname: string): boolean {
	return (
		!isNonLocalizedPath(pathname) &&
		!pathname.startsWith("/_next/") &&
		!isStaticFilePath(pathname)
	);
}

export function isRootRelativeHref(href: string): boolean {
	return href.startsWith("/") && !href.startsWith("//") && !href.includes("\\");
}

const METADATA_IMAGE_PATHS: readonly RegExp[] = [
	/^\/sellers\/\d{1,19}\/apple-icon-[0-9a-z]{6}$/,
];

export function isMetadataImagePath(pathname: string): boolean {
	return METADATA_IMAGE_PATHS.some((pattern) => pattern.test(pathname));
}

export function canonicalPathname(rawPathname: string): string {
	return rawPathname.replace(/%[2-7][\dA-F]/gi, (encoded) => {
		const char = decodeURIComponent(encoded);
		return /[\w.~-]/.test(char) ? char : encoded;
	});
}

export function routingPathname(rawPathname: string): string | null {
	let decoded: string;
	try {
		decoded = decodeURI(rawPathname);
	} catch {
		return null;
	}
	return decoded
		.replace(/\\/g, "%5C")
		.replace(/[\t\n\r]/g, "")
		.replace(/\/+/g, "/");
}

export function surfaceOfPath(pathname: string): Surface {
	return SELLER_SURFACE_PREFIXES.some((prefix) => underPrefix(pathname, prefix))
		? "seller"
		: "buyer";
}

export interface SplitPath {
	locale: AppLocale | null;

	prefix: string;

	pathname: string;
}

export function splitLocale(
	rawPathname: string,
	locales: readonly AppLocale[] = allRoutableLocales(),
): SplitPath {
	for (const locale of locales) {
		if (rawPathname === `/${locale}`) {
			return { locale, prefix: `/${locale}`, pathname: "/" };
		}
		if (rawPathname.startsWith(`/${locale}/`)) {
			return {
				locale,
				prefix: `/${locale}`,
				pathname: rawPathname.slice(locale.length + 1),
			};
		}
	}
	return { locale: null, prefix: "", pathname: rawPathname };
}

export function stripLocale(rawPathname: string): string {
	return splitLocale(rawPathname).pathname;
}

export const STRIP_LOCALE_SCRIPT = `function(p){var l=${JSON.stringify(supportedLocales)};for(var i=0;i<l.length;i++){var x="/"+l[i];if(p===x)return"/";if(p.indexOf(x+"/")===0)return p.slice(x.length)}return p}`;

export function localePrefix(locale: AppLocale): string {
	return locale === defaultLocale ? "" : `/${locale}`;
}

export function withLocale(path: string, locale: AppLocale): string {
	if (!path.startsWith("/")) {
		throw new Error(`withLocale: path must start with "/" (got "${path}")`);
	}
	const prefix = localePrefix(locale);
	if (prefix === "") return path;
	return path === "/" ? prefix : `${prefix}${path}`;
}

export function isLocaleRoutableFor(
	locale: AppLocale,
	pathname: string,
	routable: (surface: Surface) => readonly AppLocale[] = routableLocales,
): boolean {
	return routable(surfaceOfPath(pathname)).includes(locale);
}
