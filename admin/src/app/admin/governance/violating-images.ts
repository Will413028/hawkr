import type { MessageInitShape } from "@bufbuild/protobuf";
import { ConnectError } from "@connectrpc/connect";
import { factsFromError } from "@hawkr/api/connect/errors";
import type { EvidenceImage } from "@hawkr/api/gen/hawkr/admin/catalog/v1alpha1/catalog_pb";
import type { ViolatingImageSelectionSchema } from "@hawkr/api/gen/hawkr/admin/moderation/v1alpha1/measure_pb";
import { documentSrc } from "@/lib/document-src";

export const IMAGE_CHOICE_REQUIRED_TEXT =
	"請選擇違規圖片，或勾選「沒有違規圖片」。";
export const CLEARED_BEFORE_TEXT = "先前判定沒有問題";
export const CONTENT_CHANGED_TEXT = "內容已變更，請重新載入後再處理。";

export interface ViolatingImage {
	id: string;
	src: string | undefined;
	alt: string;
	repostDetectable: boolean;
	clearedBefore: boolean;
}

export interface ImageSelection {
	ids: readonly string[];
	none: boolean;
}

export const EMPTY_IMAGE_SELECTION: ImageSelection = { ids: [], none: false };

export function hasImageChoice(selection: ImageSelection): boolean {
	return selection.none || selection.ids.length > 0;
}

export function violatingImagesValue(
	selection: ImageSelection,
): MessageInitShape<typeof ViolatingImageSelectionSchema> {
	return selection.none
		? { choice: { case: "none", value: {} } }
		: {
				choice: {
					case: "images",
					value: { originalAssetIds: [...selection.ids] },
				},
			};
}

export function evidenceViolatingImages(
	images: readonly EvidenceImage[],
): ViolatingImage[] {
	const unique = new Map<string, ViolatingImage>();
	for (const image of images) {
		if (unique.has(image.originalAssetId)) continue;
		unique.set(image.originalAssetId, {
			id: image.originalAssetId,
			src: documentSrc(image.viewUri),
			alt: image.alt,
			repostDetectable: image.repostDetectable,
			clearedBefore: image.previousClearanceTime !== undefined,
		});
	}
	return [...unique.values()];
}

export function isContentChanged(caught: unknown): boolean {
	return factsFromError(ConnectError.from(caught)).fieldErrors.some((error) =>
		/(content_identity|snapshot_id|violating_images)$/.test(error.field),
	);
}
