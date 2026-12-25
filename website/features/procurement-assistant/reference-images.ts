import { create } from "@bufbuild/protobuf";
import {
	type ReferenceImage,
	type ReferenceImageList,
	ReferenceImageListSchema,
} from "@hawkr/api/gen/hawkr/procurement/v1alpha1/procurement_pb";
import { createTranslator } from "next-intl";
import { activeLocale } from "@/lib/intl/active-locale";
import { messagesFor } from "@/lib/intl/config";
import { imageUri } from "@/lib/media/image";

export const MAX_REFERENCE_IMAGES = 3;

export interface AttachedImage {
	key: string;
	url?: string;
	referenceImageId?: string;
	stagedToken?: string;
}

export function withoutRemovedImages(images: AttachedImage[]): AttachedImage[] {
	return images.filter((image) => image.url !== undefined);
}

export function referenceImagesAnswerText(count: number): string {
	const locale = activeLocale();
	const t = createTranslator({
		locale,
		messages: messagesFor(locale),
		namespace: "procurementAssistant",
	});
	return t("referenceImagesAnswer", { count });
}

export function referenceImagesFromProto(
	images: ReferenceImage[],
): AttachedImage[] | undefined {
	if (images.length === 0) return undefined;
	return images.map((image) => ({
		key: image.referenceImageId,
		referenceImageId: image.referenceImageId,
		url: imageUri(image.image, "thumb"),
	}));
}

export function referenceImagesToProto(
	images: AttachedImage[],
): ReferenceImageList {
	return create(ReferenceImageListSchema, {
		images: images.map((image) => ({
			source: image.stagedToken
				? { case: "stagedToken" as const, value: image.stagedToken }
				: {
						case: "referenceImageId" as const,
						value: image.referenceImageId ?? "",
					},
		})),
	});
}
