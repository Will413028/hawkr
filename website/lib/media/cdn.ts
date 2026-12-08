import { getEnv } from "@/lib/config/env";
import { isGifMedia } from "@/lib/media/gif";
import type { ImagePreset } from "./image-presets.generated";

export { isGifMedia } from "@/lib/media/gif";

export type { ImagePreset };

export function postCardPresetForMedia(
	value: string | null | undefined,
	stillPreset: ImagePreset = "card",
): ImagePreset {
	return isGifMedia(value) ? "motion" : stillPreset;
}

const OBJECT_KEY_NAMESPACES: ReadonlySet<string> = new Set([
	"public",
	"secure",
	"tmp",
	"i",
]);

function isLocalPublicAsset(value: string): boolean {
	if (!value.startsWith("/")) return false;
	if (value[1] === "/" || value[1] === "\\") return false;
	const firstSegment = value.slice(1).split(/[/?#]/, 1)[0];
	return !OBJECT_KEY_NAMESPACES.has(firstSegment);
}

export function isMediaGatewayEnabled(): boolean {
	return getEnv().mediaBaseUrl.length > 0;
}

function isPassthrough(value: string): boolean {
	return (
		value.startsWith("http://") ||
		value.startsWith("https://") ||
		value.startsWith("data:") ||
		value.startsWith("blob:") ||
		isLocalPublicAsset(value)
	);
}

function isConfiguredMediaHost(hostname: string): boolean {
	const base = getEnv().mediaBaseUrl;
	if (!base) return false;
	return (
		normalizeMediaHostname(new URL(base).hostname) ===
		normalizeMediaHostname(hostname)
	);
}

export function isConfiguredMediaUrl(url: URL): boolean {
	const base = getEnv().mediaBaseUrl;
	if (!base) return false;
	const origin = new URL(base);
	return (
		url.protocol === origin.protocol &&
		url.port === origin.port &&
		isConfiguredMediaHost(url.hostname)
	);
}

export function normalizeMediaHostname(hostname: string): string {
	return hostname.toLowerCase().replace(/\.+$/, "");
}

interface RestoredMediaObject {
	objectKey: string;
	sourceUrl: URL;

	hasOpaqueSuffix: boolean;
}

function restoreMediaObjectKey(value: string): RestoredMediaObject | null {
	let sourceUrl: URL;
	try {
		sourceUrl = new URL(value);
	} catch {
		return null;
	}
	if (!isConfiguredMediaHost(sourceUrl.hostname)) return null;
	let rest = sourceUrl.pathname.replace(/^\/+/, "");
	if (rest.startsWith("i/")) {
		const afterI = rest.slice(2);
		const idx = afterI.indexOf("/");
		if (idx >= 0) rest = afterI.slice(idx + 1);
	}
	return {
		objectKey: rest,
		sourceUrl,
		hasOpaqueSuffix: value.includes("?") || value.includes("#"),
	};
}

export function buildImageUrl(
	value: string | null | undefined,
	preset: ImagePreset = "original",
): string {
	if (!value) return "";
	const trimmed = value.trim();
	if (!trimmed) return "";

	const base = getEnv().mediaBaseUrl;

	const restored = restoreMediaObjectKey(trimmed);
	if (restored !== null) {
		if (restored.hasOpaqueSuffix) return trimmed;
		return `${base}/i/${preset}/${restored.objectKey}`;
	}
	if (isPassthrough(trimmed)) return trimmed;
	if (!base) return "";
	const key = trimmed.startsWith("/") ? trimmed.slice(1) : trimmed;
	return `${base}/i/${preset}/${key}`;
}

export function toObjectKey(value: string | null | undefined): string {
	if (!value) return "";
	const trimmed = value.trim();
	if (!trimmed) return "";
	const restored = restoreMediaObjectKey(trimmed);
	if (restored) return restored.hasOpaqueSuffix ? "" : restored.objectKey;
	if (isPassthrough(trimmed)) return "";
	return trimmed.startsWith("/") ? trimmed.slice(1) : trimmed;
}

export function resolveCdnUrl(value: string | null | undefined): string {
	return buildImageUrl(value, "original");
}

export type LegacyOssPreset =
	| "avatar"
	| "productThumb"
	| "feedCard"
	| "cardThumb"
	| "productDetail"
	| "sellerCover";

const LEGACY_PRESET_MAP: Record<LegacyOssPreset, ImagePreset> = {
	avatar: "avatar",
	productThumb: "thumb",
	feedCard: "card",
	cardThumb: "card",
	productDetail: "detail",
	sellerCover: "banner",
};

export function ossImageUrl(
	value: string | null | undefined,
	preset: LegacyOssPreset,
): string {
	return buildImageUrl(value, LEGACY_PRESET_MAP[preset]);
}
