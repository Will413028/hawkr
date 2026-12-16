import { buildImageUrl } from "./media";

export function resolveOssUrl(url: string): string | null {
	return buildImageUrl(url, "original") || null;
}
