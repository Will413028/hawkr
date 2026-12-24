import { CodedError, type ErrorCode } from "@/lib/errors/coded";
import {
	type CropAreaPixels,
	calculateContainedOutputSize,
} from "@/lib/media/crop";
import type {
	GifCropErrorCode,
	GifCropWorkerRequest,
	GifCropWorkerResponse,
} from "@/lib/media/gif-crop-protocol";
import type { GifEditSettings } from "@/lib/media/gif-edit";

export {
	GIF_CROP_MAX_DECODED_PIXELS,
	GIF_CROP_MAX_DIMENSION,
	GIF_CROP_MAX_FRAMES,
	GIF_CROP_MAX_LOGICAL_PIXELS,
} from "@/lib/media/gif-crop-protocol";

import { isGifUploadFile, normalizeGifUploadFile } from "@/lib/media/gif";
import {
	GIF_CROP_MAX_BYTES as PROTOCOL_MAX_BYTES,
	GIF_CROP_MAX_EDGE as PROTOCOL_MAX_EDGE,
} from "@/lib/media/gif-crop-protocol";

export const GIF_CROP_MAX_BYTES = PROTOCOL_MAX_BYTES;
export const GIF_CROP_MAX_EDGE = PROTOCOL_MAX_EDGE;

export class GifCropError extends CodedError {
	readonly failure: GifCropErrorCode;

	constructor(failure: GifCropErrorCode, code: ErrorCode) {
		super(code);
		this.name = "GifCropError";
		this.failure = failure;
	}
}

export interface AnimatedGifCropOptions extends GifEditSettings {
	containAspect: number;
	maxOutput?: number;

	autoFit?: boolean;
	signal?: AbortSignal;
	onProgress?: (progress: number) => void;
}

function abortError(): DOMException {
	return new DOMException("gif processing aborted", "AbortError");
}

function assertCropArea(area: CropAreaPixels): void {
	for (const value of [area.x, area.y, area.width, area.height]) {
		if (!Number.isFinite(value)) {
			throw new GifCropError("invalid-crop", "gif.cropInvalidRetry");
		}
	}
	if (area.x < 0 || area.y < 0 || area.width <= 0 || area.height <= 0) {
		throw new GifCropError("invalid-crop", "gif.cropInvalidRetry");
	}
}

export async function cropAnimatedGifFile(
	file: File,
	area: CropAreaPixels,
	options: AnimatedGifCropOptions,
): Promise<File> {
	if (!isGifUploadFile(file)) {
		throw new GifCropError("invalid-file", "gif.notAnimated");
	}
	if (file.size > GIF_CROP_MAX_BYTES) {
		throw new GifCropError("resource-limit", "gif.tooLarge");
	}
	assertCropArea(area);
	if (!Number.isFinite(options.containAspect) || options.containAspect <= 0) {
		throw new GifCropError("invalid-crop", "gif.ratioInvalid");
	}
	if (options.signal?.aborted) throw abortError();
	const requestedMaxOutput = options.maxOutput ?? GIF_CROP_MAX_EDGE;
	if (!Number.isFinite(requestedMaxOutput) || requestedMaxOutput < 4) {
		throw new GifCropError("invalid-crop", "gif.outputSizeInvalid");
	}
	const maxOutput = Math.min(requestedMaxOutput, GIF_CROP_MAX_EDGE);
	const candidateSizes = options.autoFit
		? [maxOutput, ...[360, 240].filter((size) => size < maxOutput)]
		: [maxOutput];
	const seenDimensions = new Set<string>();
	const outputSizes = candidateSizes.filter((size) => {
		const { width, height } = calculateContainedOutputSize(
			area.width,
			area.height,
			options.containAspect,
			size,
		);
		const key = `${width}x${height}`;
		if (seenDimensions.has(key)) return false;
		seenDimensions.add(key);
		return true;
	});

	const normalized = normalizeGifUploadFile(file);
	let buffer = await normalized.arrayBuffer();
	if (options.signal?.aborted) throw abortError();
	if (buffer.byteLength < 6) {
		throw new GifCropError("invalid-file", "gif.corrupt");
	}
	const signature = String.fromCharCode(...new Uint8Array(buffer, 0, 6));
	if (signature !== "GIF87a" && signature !== "GIF89a") {
		throw new GifCropError("invalid-file", "gif.corrupt");
	}
	if (typeof Worker === "undefined" || typeof OffscreenCanvas === "undefined") {
		throw new GifCropError("unsupported-browser", "gif.browserUnsupported");
	}

	for (let attempt = 0; attempt < outputSizes.length; attempt += 1) {
		if (options.signal?.aborted) throw abortError();
		if (attempt > 0) {
			buffer = await normalized.arrayBuffer();
			if (options.signal?.aborted) throw abortError();
		}
		try {
			const result = await runWorkerAttempt(normalized, buffer, area, {
				...options,
				maxOutput: outputSizes[attempt],
				onProgress: (progress) =>
					options.onProgress?.((attempt + progress) / outputSizes.length),
			});
			if (options.signal?.aborted) throw abortError();
			try {
				options.onProgress?.(1);
			} catch {}
			return result;
		} catch (error) {
			if (options.signal?.aborted) throw abortError();
			if (
				!(error instanceof GifCropError) ||
				(error.failure !== "output-too-large" &&
					error.failure !== "output-resource-limit") ||
				attempt === outputSizes.length - 1
			) {
				throw error;
			}
		}
	}
	throw new GifCropError("processing-failed", "gif.processFailed");
}

function runWorkerAttempt(
	normalized: File,
	buffer: ArrayBuffer,
	area: CropAreaPixels,
	options: AnimatedGifCropOptions & { maxOutput: number },
): Promise<File> {
	return new Promise<File>((resolve, reject) => {
		const worker = new Worker(
			new URL("./gif-crop.worker.ts", import.meta.url),
			{ type: "module" },
		);
		let settled = false;
		let lastProgress = 0;

		const cleanup = () => {
			worker.onmessage = null;
			worker.onerror = null;
			worker.terminate();
			options.signal?.removeEventListener("abort", handleAbort);
		};
		const reportProgress = (progress: number) => {
			try {
				options.onProgress?.(progress);
			} catch {}
		};
		const settleReject = (error: unknown) => {
			if (settled) return;
			settled = true;
			cleanup();
			reject(error);
		};
		const handleAbort = () => settleReject(abortError());

		worker.onmessage = (event: MessageEvent<GifCropWorkerResponse>) => {
			if (settled) return;
			const message = event.data;
			if (message.type === "progress") {
				const progress = Math.max(lastProgress, Math.min(1, message.progress));
				lastProgress = progress;
				reportProgress(progress);
				return;
			}
			if (message.type === "error") {
				settleReject(new GifCropError(message.failure, message.code));
				return;
			}
			if (message.buffer.byteLength > GIF_CROP_MAX_BYTES) {
				settleReject(
					new GifCropError("output-too-large", "gif.outputTooLargeShorten"),
				);
				return;
			}

			settled = true;
			cleanup();
			reportProgress(1);
			const base = normalized.name.replace(/\.gif$/i, "") || "post-animation";
			resolve(
				new File([message.buffer], `${base}-crop.gif`, {
					type: "image/gif",
					lastModified: normalized.lastModified,
				}),
			);
		};
		worker.onerror = () => {
			settleReject(
				new GifCropError("processing-failed", "gif.processFailedNotUploaded"),
			);
		};
		options.signal?.addEventListener("abort", handleAbort, { once: true });

		if (options.signal?.aborted) {
			handleAbort();
			return;
		}
		const request: GifCropWorkerRequest = {
			type: "crop",
			buffer,
			area: { ...area },
			containAspect: options.containAspect,
			maxOutput: options.maxOutput,
			maxFps: options.maxFps,
			startTimeMs: options.startTimeMs,
			endTimeMs: options.endTimeMs,
		};
		try {
			worker.postMessage(request, [buffer]);
		} catch {
			settleReject(new GifCropError("processing-failed", "gif.processFailed"));
		}
	});
}
