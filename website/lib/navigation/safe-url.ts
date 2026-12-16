export function safeRedirectUrl(value: string | null | undefined): string {
	if (!value) return "";
	try {
		const url = new URL(value, window.location.origin);
		if (url.protocol !== "https:" && url.protocol !== "http:") return "";
		return url.toString();
	} catch {
		return "";
	}
}
