import type { ImagePreset } from "./image-presets.generated";

export type { ImagePreset };

function mediaBaseUrl(): string {
	return (process.env.NEXT_PUBLIC_MEDIA_BASE_URL ?? "")
		.trim()
		.replace(/\/$/, "");
}

export function isMediaGatewayEnabled(): boolean {
	return mediaBaseUrl().length > 0;
}

function isPassthrough(value: string): boolean {
	return (
		value.startsWith("http://") ||
		value.startsWith("https://") ||
		value.startsWith("data:") ||
		value.startsWith("blob:")
	);
}

function configuredMediaHost(): string | null {
	const base = mediaBaseUrl();
	if (!base) return null;
	try {
		return new URL(base).host;
	} catch {
		return null;
	}
}

function restoreMediaObjectKey(value: string): string | null {
	let host: string;
	let pathname: string;
	try {
		const u = new URL(value);
		host = u.host;
		pathname = u.pathname;
	} catch {
		return null;
	}
	if (host !== configuredMediaHost()) return null;
	let rest = pathname.replace(/^\/+/, "");
	if (rest.startsWith("i/")) {
		const afterI = rest.slice(2);
		const idx = afterI.indexOf("/");
		if (idx >= 0) rest = afterI.slice(idx + 1);
	}
	return rest;
}

export function buildImageUrl(
	value: string | null | undefined,
	preset: ImagePreset = "original",
): string {
	if (!value) return "";
	const trimmed = value.trim();
	if (!trimmed) return "";

	const base = mediaBaseUrl();

	const restored = restoreMediaObjectKey(trimmed);
	if (restored !== null) return `${base}/i/${preset}/${restored}`;
	if (isPassthrough(trimmed)) return trimmed;
	if (!base) return "";
	const key = trimmed.startsWith("/") ? trimmed.slice(1) : trimmed;
	return `${base}/i/${preset}/${key}`;
}
