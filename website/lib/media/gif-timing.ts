import { CodedError } from "@/lib/errors/coded";

export const GIF_BROWSER_SHORT_DELAY_MS = 100;

export const GIF_MIN_PLAYBACK_DELAY_MS = 20;

export function getGifPlaybackDelayMs(rawDelayMs: number): number {
	if (
		!Number.isInteger(rawDelayMs) ||
		rawDelayMs < 0 ||
		rawDelayMs % 10 !== 0
	) {
		throw new CodedError("gif.timingInvalid");
	}
	return rawDelayMs < GIF_MIN_PLAYBACK_DELAY_MS
		? GIF_BROWSER_SHORT_DELAY_MS
		: rawDelayMs;
}
