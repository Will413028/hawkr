export function productIdFromStorefrontPreviewHref(
	href: string | null,
): string | null {
	if (!href || href.startsWith("//")) return null;
	const match = /^\/products\/([^/?#]+)\/?$/.exec(href);
	if (!match) return null;

	try {
		const id = decodeURIComponent(match[1]);
		return /^\d+$/.test(id) ? id : null;
	} catch {
		return null;
	}
}
