export function productIdFromStorefrontPreviewHref(
	href: string | null,
): string | null {
	if (!href || href.startsWith("//")) return null;
	const match = /^\/products\/([^/?#]+)\/?$/.exec(href);
	if (!match) return null;

	try {
		const id = decodeURIComponent(match[1]);
		return id.includes("/") ? null : id;
	} catch {
		return null;
	}
}
