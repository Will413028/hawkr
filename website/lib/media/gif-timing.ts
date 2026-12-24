import { UserFacingError } from "@/lib/errors/user-facing-error";

export const GIF_BROWSER_SHORT_DELAY_MS = 100;

export const GIF_MIN_PLAYBACK_DELAY_MS = 20;

export function getGifPlaybackDelayMs(rawDelayMs: number): number {
	if (
		!Number.isInteger(rawDelayMs) ||
		rawDelayMs < 0 ||
		rawDelayMs % 10 !== 0
	) {
		throw new UserFacingError("GIF 動畫時間無效，請更換檔案。");
	}
	return rawDelayMs < GIF_MIN_PLAYBACK_DELAY_MS
		? GIF_BROWSER_SHORT_DELAY_MS
		: rawDelayMs;
}
