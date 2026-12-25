import type { ErrorCode } from "@/lib/errors/coded";
import type { CropAreaPixels } from "@/lib/media/crop";

export const GIF_CROP_MAX_BYTES = 10 * 1024 * 1024;

export const GIF_CROP_MAX_EDGE = 720;

export const GIF_CROP_MAX_LOGICAL_PIXELS = 2_500_000;

export const GIF_CROP_MAX_DIMENSION = 4096;

export const GIF_CROP_MAX_FRAMES = 180;

export const GIF_CROP_MAX_SOURCE_FRAMES = 1_024;

export const GIF_CROP_MAX_DECODED_PIXELS = 240_000_000;

export const GIF_CROP_MAX_OUTPUT_PIXELS = 80_000_000;

export const GIF_CROP_MAX_RECORDS = 2_048;

export const GIF_CROP_MAX_SUB_BLOCKS = 50_000;

export type GifCropErrorCode =
	| "invalid-file"
	| "invalid-crop"
	| "resource-limit"
	| "unsupported-browser"
	| "output-too-large"
	| "output-resource-limit"
	| "processing-failed";

export interface GifCropWorkerRequest {
	type: "crop";
	buffer: ArrayBuffer;
	area: CropAreaPixels;
	containAspect: number;
	maxOutput: number;
	maxFps?: number;
	startTimeMs?: number;
	endTimeMs?: number;
}

export type GifCropWorkerResponse =
	| { type: "progress"; progress: number }
	| { type: "done"; buffer: ArrayBuffer }
	| { type: "error"; failure: GifCropErrorCode; code: ErrorCode };
